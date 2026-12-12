package memory_test

import (
	"testing"

	"github.com/ceesmag/sqs-project/internal/account"
	"github.com/ceesmag/sqs-project/internal/account/accounttest"
	"github.com/ceesmag/sqs-project/internal/store/memory"
)

func TestStore_AccountContract(t *testing.T) {
	t.Parallel()

	accounttest.StoreContract(t, func(*testing.T) account.Store {
		return memory.New()
	})
}
