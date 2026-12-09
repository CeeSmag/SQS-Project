package memory_test

import (
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/account/accounttest"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
)

func TestStore_AccountContract(t *testing.T) {
	t.Parallel()

	accounttest.StoreContract(t, func(*testing.T) account.Store {
		return memory.New()
	})
}
