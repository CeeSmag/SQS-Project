package memory_test

import (
	"testing"

	"github.com/ceesmag/sqs-project/internal/store/memory"
	"github.com/ceesmag/sqs-project/internal/tracker"
	"github.com/ceesmag/sqs-project/internal/tracker/trackertest"
)

func TestStore_Contract(t *testing.T) {
	t.Parallel()

	trackertest.StoreContract(t, func(*testing.T) tracker.Store {
		return memory.New()
	})
}
