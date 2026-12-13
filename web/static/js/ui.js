// Small conveniences shared by every page. Pages work without this file: the
// notice hides itself through CSS and every form is a plain POST.
(() => {
  "use strict";

  // Screen readers skip status text that is already in the page when it
  // loads, so put the notice back once the page has settled.
  const notice = document.querySelector("[data-notice]");
  if (notice) {
    const status = notice.querySelector('[role="status"]');
    const message = status.textContent;
    status.textContent = "";
    window.setTimeout(() => {
      status.textContent = message;
    }, 100);

    const close = notice.querySelector("[data-notice-close]");
    close.hidden = false;
    close.addEventListener("click", () => notice.remove());
  }

  // After a rejected form, go to the first field to correct; after adding a
  // step, go to the next empty one. This waits for the load event because the
  // browser clears the focus when it jumps to the #fragment in the address.
  const next = document.querySelector("details[data-focus][open]");
  const target =
    document.querySelector('main [aria-invalid="true"]') ||
    (next && document.getElementById(next.dataset.focus));
  if (target) {
    window.addEventListener("load", () => {
      window.setTimeout(() => {
        if (document.activeElement !== document.body) {
          return; // the visitor is already somewhere else
        }
        target.focus({ preventScroll: true });
        target.scrollIntoView({ block: "center" });
      });
    });
  }

  // Opening a form moves the cursor to its first field.
  document.querySelectorAll("main details").forEach((details) => {
    details.querySelector("summary")?.addEventListener("click", () => {
      if (details.open) {
        return;
      }
      window.requestAnimationFrame(() => {
        details
          .querySelector("input:not([type=hidden]):not([type=checkbox]), textarea")
          ?.focus();
      });
    });
  });

  // On phones the project's pages scroll sideways; show the open one.
  const tab = document.querySelector('.tab[aria-current="true"]');
  const tabs = tab?.closest("nav");
  if (tabs) {
    tabs.scrollLeft = tab.offsetLeft - (tabs.clientWidth - tab.offsetWidth) / 2;
  }

  // A button that only saves a choice stays away until the choice changes.
  document.querySelectorAll("button[data-when-changed]").forEach((button) => {
    const form = button.form;
    const update = () => {
      button.hidden = ![...form.querySelectorAll("option")].some(
        (option) => option.selected !== option.defaultSelected,
      );
    };
    form.addEventListener("change", update);
    update();
  });

  // Chat and mail forms have their own handling in forms.js.
  const isOwnForm = (form) =>
    form instanceof HTMLFormElement &&
    form.method === "post" &&
    !form.hasAttribute("data-enhanced-form");

  // Fields the visitor touched; a field put back as it was is not unsaved.
  const touched = new Set();
  const isUnsaved = (field) => {
    if (field.form.dataset.submitting === "true") {
      return false;
    }
    if (field instanceof HTMLSelectElement) {
      return [...field.options].some((option) => option.selected !== option.defaultSelected);
    }
    if (field.type === "checkbox" || field.type === "radio") {
      return field.checked !== field.defaultChecked;
    }
    return !("defaultValue" in field) || field.value !== field.defaultValue;
  };

  document.addEventListener("input", (event) => {
    if (isOwnForm(event.target.form) && event.target.closest("main")) {
      touched.add(event.target);
    }
  });

  const release = () => {
    document.querySelectorAll('form[data-submitting="true"]').forEach((form) => {
      if (!isOwnForm(form)) {
        return;
      }
      delete form.dataset.submitting;
      form.querySelectorAll('[aria-busy="true"]').forEach((button) => button.removeAttribute("aria-busy"));
    });
  };

  // A second click while a form is being sent does nothing.
  document.addEventListener("submit", (event) => {
    const form = event.target;
    if (!isOwnForm(form) || event.defaultPrevented) {
      return;
    }
    if (form.dataset.submitting === "true") {
      event.preventDefault();
      return;
    }
    form.dataset.submitting = "true";
    event.submitter?.setAttribute("aria-busy", "true");
  });

  // Sending one form still warns about unsaved text in another.
  window.addEventListener("beforeunload", (event) => {
    if ([...touched].some(isUnsaved)) {
      event.preventDefault();
      // Runs only when the visitor chooses to stay: the form that was being
      // sent must work again.
      window.setTimeout(release);
    }
  });

  // The back button can bring the page back exactly as it was left.
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) {
      release();
    }
  });
})();
