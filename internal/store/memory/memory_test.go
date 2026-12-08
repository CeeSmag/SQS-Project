package memory_test

import (
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker/trackertest"
)

func TestStore_Contract(t *testing.T) {
	t.Parallel()

	trackertest.StoreContract(t, func(*testing.T) tracker.Store {
		return memory.New()
	})
}
