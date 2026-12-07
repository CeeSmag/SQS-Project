(() => {
  "use strict";

  const forms = document.querySelectorAll("form[data-enhanced-form]");
  if (forms.length === 0) {
    return;
  }

  const supportsUserInvalid = CSS.supports("selector(:user-invalid)");
  const dirtyState = new WeakMap();
  const flagged = new WeakSet();
  const announced = new WeakSet();

  // Single polite live region for deferred post-interaction field errors.
  const announcer = document.createElement("div");
  announcer.setAttribute("aria-live", "polite");
  announcer.classList.add("visually-hidden");
  document.body.append(announcer);

  let announceTimer = null;
  let announcedField = null;

  const linkError = (el, shown) => {
    const errorId = el.dataset.error;
    if (!errorId) {
      return;
    }
    const ids = (el.getAttribute("aria-describedby") || "")
      .split(/\s+/)
      .filter((id) => id && id !== errorId);
    if (shown) {
      ids.push(errorId);
    }
    if (ids.length > 0) {
      el.setAttribute("aria-describedby", ids.join(" "));
    } else {
      el.removeAttribute("aria-describedby");
    }
  };

  const spokenText = (node) => {
    const copy = node.cloneNode(true);
    copy.querySelectorAll('[aria-hidden="true"]').forEach((n) => n.remove());
    return copy.textContent.replace(/\s+/g, " ").trim();
  };

  const announceError = (el) => {
    const errorEl = document.getElementById(el.dataset.error || "");
    if (!errorEl) {
      return;
    }
    const labelText = el.labels?.[0] ? `${spokenText(el.labels[0])}: ` : "";
    window.clearTimeout(announceTimer);
    announcer.textContent = "";
    announcedField = el;
    announceTimer = window.setTimeout(() => {
      announcer.textContent = labelText + spokenText(errorEl);
    }, 500);
  };

  const syncAria = (el, shouldAnnounce = false) => {
    if (!el || !el.matches?.("input, select, textarea") || el.disabled) {
      return;
    }

    let isInvalid = false;
    if (supportsUserInvalid) {
      isInvalid = el.matches(":user-invalid");
    } else {
      const state = dirtyState.get(el);
      if (state && state.hasInteracted && state.hasBlurred) {
        isInvalid = !el.validity.valid;
        el.classList.toggle("user-invalid-fallback", isInvalid);
        el.classList.toggle("user-valid-fallback", !isInvalid);
      }
    }

    if (isInvalid) {
      if (shouldAnnounce && !announced.has(el)) {
        announceError(el);
        announced.add(el);
      }
      el.setAttribute("aria-invalid", "true");
      linkError(el, true);
      flagged.add(el);
    } else if (flagged.has(el) || el.getAttribute("aria-invalid") !== "true") {
      el.setAttribute("aria-invalid", "false");
      linkError(el, false);
      flagged.delete(el);
      announced.delete(el);
      if (announcedField === el) {
        window.clearTimeout(announceTimer);
        announcer.textContent = "";
      }
    }
  };

  forms.forEach((form) => {
    form.querySelectorAll("input, select, textarea").forEach((el) => {
      if (!el.disabled && !el.hasAttribute("aria-invalid")) {
        el.setAttribute("aria-invalid", "false");
      }
    });

    form.addEventListener(
      "blur",
      (event) => {
        const el = event.target;
        if (!el.matches?.("input, select, textarea")) {
          return;
        }
        const state = dirtyState.get(el) || { hasInteracted: false, hasBlurred: false };
        state.hasBlurred = true;
        dirtyState.set(el, state);
        syncAria(el, true);
      },
      true
    );

    form.addEventListener("input", (event) => {
      const el = event.target;
      if (!el.matches?.("input, select, textarea")) {
        return;
      }
      const state = dirtyState.get(el) || { hasInteracted: false, hasBlurred: false };
      state.hasInteracted = true;
      dirtyState.set(el, state);
      syncAria(el, false);
    });

    form.addEventListener(
      "invalid",
      (event) => {
        const el = event.target;
        dirtyState.set(el, { hasInteracted: true, hasBlurred: true });
        announced.add(el);
        syncAria(el, false);
      },
      true
    );

    // IME-safe Ctrl/Cmd+Enter submit for textarea inputs.
    form.addEventListener("keydown", (event) => {
      if (event.isComposing || event.keyCode === 229) {
        return;
      }
      const isModifierSubmit = (event.ctrlKey || event.metaKey) && event.key === "Enter";
      if (isModifierSubmit && event.target.matches?.("textarea")) {
        event.preventDefault();
        form.requestSubmit();
      }
    });

    // Busy state: the submit event only fires after native validation passes,
    // so a double submit is prevented without blocking invalid-field feedback.
    form.addEventListener("submit", () => {
      const button = form.querySelector('button[type="submit"]');
      if (!button || button.disabled) {
        return;
      }
      const label = button.dataset.sendingLabel;
      const textEl = button.querySelector("span");
      if (label && textEl) {
        textEl.dataset.idleLabel = textEl.textContent;
        textEl.textContent = label;
      }
      button.setAttribute("aria-busy", "true");
      button.setAttribute("aria-disabled", "true");
      form.dataset.submitting = "true";
    });
  });

  // Ignore repeat submits while a request is already in flight.
  document.addEventListener(
    "submit",
    (event) => {
      const form = event.target;
      if (form instanceof HTMLFormElement && form.dataset.submitting === "true") {
        event.preventDefault();
      }
    },
    true
  );

  // Restore idle buttons when the page is shown again from the back/forward cache.
  window.addEventListener("pageshow", (event) => {
    if (!event.persisted) {
      return;
    }
    forms.forEach((form) => {
      delete form.dataset.submitting;
      form.querySelectorAll('button[aria-busy="true"]').forEach((button) => {
        button.removeAttribute("aria-busy");
        button.removeAttribute("aria-disabled");
        const textEl = button.querySelector("span[data-idle-label]");
        if (textEl) {
          textEl.textContent = textEl.dataset.idleLabel;
        }
      });
    });
  });

  // Live "used / max" character counters next to textarea labels.
  document.querySelectorAll("[data-counter-for]").forEach((counter) => {
    const field = document.getElementById(counter.dataset.counterFor);
    const max = Number(field?.getAttribute("maxlength"));
    if (!field || !max || field.disabled) {
      return;
    }
    const update = () => {
      const used = field.value.length;
      counter.textContent = `${used} / ${max}`;
      counter.classList.toggle("is-near", used >= max * 0.9);
    };
    field.addEventListener("input", update);
    update();
  });

  // Suggested chat prompts fill the composer; hidden until JS can wire them.
  document.querySelectorAll("[data-suggestions]").forEach((list) => {
    const prompt = document.getElementById("prompt");
    if (!prompt || prompt.disabled) {
      return;
    }
    list.hidden = false;
    list.addEventListener("click", (event) => {
      const button = event.target.closest?.("[data-suggest]");
      if (!button) {
        return;
      }
      prompt.value = button.dataset.suggest;
      prompt.dispatchEvent(new Event("input", { bubbles: true }));
      prompt.focus();
      prompt.setSelectionRange(prompt.value.length, prompt.value.length);
    });
  });

  // Keep the latest chat message in view.
  document.querySelectorAll("[data-chat-body]").forEach((body) => {
    body.scrollTop = body.scrollHeight;
  });
})();
