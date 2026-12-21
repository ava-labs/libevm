// Copyright 2026 the libevm authors.
//
// The libevm additions to go-ethereum are free software: you can redistribute
// them and/or modify them under the terms of the GNU Lesser General Public License
// as published by the Free Software Foundation, either version 3 of the License,
// or (at your option) any later version.
//
// The libevm additions are distributed in the hope that they will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU Lesser
// General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see
// <http://www.gnu.org/licenses/>.

package filters

import (
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/ava-labs/libevm"
	"github.com/ava-labs/libevm/core"
	"github.com/ava-labs/libevm/core/rawdb"
	"github.com/ava-labs/libevm/core/types"
	"github.com/ava-labs/libevm/event"
	"github.com/ava-labs/libevm/rpc"
)

type bloomOverriderBackend struct {
	*testBackend
	overridden chan struct{}
}

var _ BloomOverrider = (*bloomOverriderBackend)(nil)

func (b *bloomOverriderBackend) OverrideHeaderBloom(header *types.Header) types.Bloom {
	b.overridden <- struct{}{}
	return header.Bloom
}

func TestBloomOverride(t *testing.T) {
	db := rawdb.NewMemoryDatabase()
	backend, sys := newTestFilterSystem(t, db, Config{})
	sut := &bloomOverriderBackend{
		testBackend: backend,
		overridden:  make(chan struct{}),
	}
	sys.backend = sut

	t.Run("lightFilterLogs", func(t *testing.T) {
		api := NewFilterAPI(sys, true /*lightMode*/)
		defer CloseAPI(api)

		id, err := api.NewFilter(FilterCriteria{})
		require.NoErrorf(t, err, "%T.NewFilter()", api)
		defer api.UninstallFilter(id)

		// If there is no historical header then the filter system returns early.
		for i := range int64(2) {
			sut.chainFeed.Send(core.ChainEvent{
				Block: types.NewBlockWithHeader(&types.Header{
					Number: big.NewInt(i),
				}),
			})
		}
		<-sut.overridden
	})

	t.Run("blockLogs", func(t *testing.T) {
		hdr := &types.Header{Number: big.NewInt(0)}
		h := hdr.Hash()
		rawdb.WriteHeader(db, hdr)
		rawdb.WriteCanonicalHash(db, h, 0)
		rawdb.WriteHeaderNumber(db, h, 0)

		go sys.NewBlockFilter(h, nil, nil).Logs(t.Context()) //nolint:errcheck // Known but irrelevant error
		<-sut.overridden
	})

	t.Run("pendingLogs", func(t *testing.T) {
		hdr := &types.Header{Number: big.NewInt(1)}
		sut.pendingBlock = types.NewBlockWithHeader(hdr)
		sut.pendingReceipts = types.Receipts{}

		n := rpc.PendingBlockNumber.Int64()
		go sys.NewRangeFilter(n, n, nil, nil).Logs(t.Context()) //nolint:errcheck // Known but irrelevant error
		<-sut.overridden
	})
}

// An eventLoopExitBackend signals when [EventSystem.eventLoop] has returned.
type eventLoopExitBackend struct {
	closeableTestBackend
	exited chan struct{}
}

func (b *eventLoopExitBackend) SubscribeChainEvent(ch chan<- core.ChainEvent) event.Subscription {
	return &exitSignalSubscription{b.closeableTestBackend.SubscribeChainEvent(ch), b.exited}
}

// An exitSignalSubscription relies on [EventSystem.eventLoop] unsubscribing
// from the [Backend] only when returning.
type exitSignalSubscription struct {
	event.Subscription
	exited chan struct{}
}

func (s *exitSignalSubscription) Unsubscribe() {
	s.Subscription.Unsubscribe()
	close(s.exited)
}

func TestSubscriptionsAfterEventLoopExit(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())

	backend := &eventLoopExitBackend{
		closeableTestBackend: closeableTestBackend{
			testBackend: testBackend{
				db: rawdb.NewMemoryDatabase(),
			},
		},
		exited: make(chan struct{}),
	}
	api := NewFilterAPI(NewFilterSystem(backend, Config{}), false)
	defer CloseAPI(api)
	es := api.events

	minedAndPending, err := es.SubscribeLogs(ethereum.FilterQuery{
		FromBlock: big.NewInt(rpc.LatestBlockNumber.Int64()),
		ToBlock:   big.NewInt(rpc.PendingBlockNumber.Int64()),
	}, make(chan []*types.Log))
	require.NoErrorf(t, err, "%T.SubscribeLogs()", es)
	subs := map[string]*Subscription{
		"heads":                  es.SubscribeNewHeads(make(chan *types.Header)),
		"pending_txs":            es.SubscribePendingTxs(make(chan []*types.Transaction)),
		"mined_and_pending_logs": minedAndPending,
	}
	// The goroutine backing a polling filter only returns once its
	// subscription's error channel is closed.
	api.NewPendingTransactionFilter(nil)

	backend.Close()
	<-backend.exited

	requireReturns := func(t *testing.T, desc string, fn func()) {
		t.Helper()
		done := make(chan struct{})
		go func() {
			defer close(done)
			fn()
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s blocked after %T.eventLoop() returned", desc, es)
		}
	}

	requireReturns(t, "SubscribeNewHeads()", func() {
		subs["heads_after_exit"] = es.SubscribeNewHeads(make(chan *types.Header))
	})
	for name, sub := range subs {
		requireReturns(t, name+" Unsubscribe()", sub.Unsubscribe)
		requireReturns(t, name+" receive from Err()", func() { <-sub.Err() })
	}
}
