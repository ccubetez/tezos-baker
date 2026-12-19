package account

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"sync"
	"time"

	"baker/internal/octez"
)

// Totals counts attestation levels, not slots or projected cycle activity.
// Level is the finalized block containing the most recently counted votes.
type Totals struct {
	Cycle      int64 `json:"cycle"`
	Level      int64 `json:"level"`
	Successful int64 `json:"successful"`
	Assigned   int64 `json:"assigned"`
	Missed     int64 `json:"missed"`
}

// ErrTotalsPending means another refresh is needed. Never display partial
// rights as the denominator of the protocol's cumulative missed_levels.
var ErrTotalsPending = errors.New("Подсчёт прав на аттестацию ещё не завершён")

var errTotalsUnavailable = errors.New("Недостаточно данных для подсчёта аттестаций")

const (
	rightsBatch = 64
	maxBatches  = 3
)

type cycleKey struct {
	port                     int
	address, chain, ancestor string
	cycle, first             int64
}

// A single in-memory entry for the selected delegate. Only assigned rights
// are cached. Participation is always read from the requested snapshot.
type cycleRights struct {
	key                 cycleKey
	through, assigned   int64
	allBakers, previous bool
}

var rightsCache struct {
	sync.Mutex
	cycleRights
}

// AttestationTotals runs separately from Inspect and all signing checks.
// Pass an unmodified Inspect report. Call again on the next refresh if
// rights backfill is incomplete. Each call does at most six loopback GETs.
func AttestationTotals(ctx context.Context, port int, r Report) (Totals, error) {
	if port <= 0 || port > 65535 || !bindBranchValid(r.snapshotHash) || !Valid(r.Address) ||
		r.Delegate != "active" || r.CyclePosition < 0 || r.CyclePosition >= r.BlocksPerCycle ||
		r.Level-r.CyclePosition <= 2 {
		return Totals{}, errTotalsUnavailable
	}
	// Wait for two confirmations and at least one attested level from
	// this cycle. This also avoids the cycle-end counter reset.
	if r.CyclePosition < 3 || !rightsCache.TryLock() {
		return Totals{}, ErrTotalsPending
	}
	defer rightsCache.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	head := endpoint(port) + localRPC("/chains/main/blocks/"+r.snapshotHash)
	block := head + "~2"
	first := r.Level - r.CyclePosition
	level := r.Level - 2
	// The ancestor anchors the cache to this branch. Don't infer results
	// across a protocol migration, which can suppress mandatory votes.
	var ancestor blockHeader
	if err := head.get(ctx, fmt.Sprintf("~%d/header", r.CyclePosition+2), &ancestor); err != nil {
		return Totals{}, err
	}
	if ancestor.Level != first-2 || ancestor.Protocol != BindProtocol || ancestor.ChainID != octez.ChainID || !bindBranchValid(ancestor.Hash) {
		return Totals{}, errTotalsUnavailable
	}
	key := cycleKey{port, r.Address, ancestor.ChainID, ancestor.Hash, r.Cycle, first}
	c := &rightsCache.cycleRights
	if c.key != key || c.through > level-1 {
		var activation *struct {
			Level int64 `json:"level"`
		}
		// If not enabled or the optional RPC is unavailable, query each
		// elapsed level instead of assuming every delegate has a duty.
		err := block.get(ctx, "/helpers/all_bakers_attest_activation_level", &activation)
		all := err == nil && activation != nil && activation.Level > 0 && activation.Level <= first
		*c = cycleRights{key: key, through: first - 2, allBakers: all}
	}
	// In 026 each inclusion block accounts for its predecessor. In
	// particular, the first block records the last level of the prior cycle.
	if err := c.advance(ctx, block, level-1); err != nil {
		return Totals{}, err
	}
	var participation struct {
		Missed *int64 `json:"missed_levels"`
	}
	if err := block.get(ctx, "/context/delegates/"+r.Address+"/participation", &participation); err != nil {
		return Totals{}, err
	}
	if participation.Missed == nil || *participation.Missed < 0 || *participation.Missed > c.assigned {
		return Totals{}, errTotalsUnavailable
	}
	return Totals{Cycle: r.Cycle, Level: level, Successful: c.assigned - *participation.Missed,
		Assigned: c.assigned, Missed: *participation.Missed}, nil
}

func (c *cycleRights) advance(ctx context.Context, block localRPC, target int64) error {
	if c.allBakers && c.through >= c.key.first {
		if c.assigned > 0 {
			c.assigned += target - c.through
		}
		c.through = target
		return nil
	}
	for i := 0; i < maxBatches && c.through < target; i++ {
		end := min(c.through+rightsBatch, target)
		if c.allBakers {
			// Check the boundary separately. The active set is constant
			// within the cycle but may change between the two levels.
			end = c.key.first
		}
		q := url.Values{"delegate": {c.key.address}}
		for level := c.through + 1; level <= end; level++ {
			q.Add("level", strconv.FormatInt(level, 10))
		}
		var rights []attestationRight
		if err := block.get(ctx, "/helpers/attestation_rights?"+q.Encode(), &rights); err != nil {
			return err
		}
		if rights == nil || int64(len(rights)) > end-c.through {
			return errTotalsUnavailable
		}
		seen := make(map[int64]bool, len(rights))
		for _, right := range rights {
			if right.Level <= c.through || right.Level > end || seen[right.Level] ||
				len(right.Delegates) != 1 || right.Delegates[0].Delegate != c.key.address {
				return errTotalsUnavailable
			}
			seen[right.Level] = true
		}
		c.previous = c.previous || seen[c.key.first-1]
		c.assigned += int64(len(seen))
		c.through = end
		if c.allBakers {
			// Participation from the previous cycle is ignored by the
			// protocol for delegates without active stake in this cycle.
			if !seen[c.key.first] {
				c.assigned = 0
			} else {
				c.assigned += target - end
			}
			// Membership may be reused without requesting rights again.
			c.through = target
		}
	}
	if c.through < target || c.previous && c.assigned == 1 && !c.allBakers {
		// A prior-cycle right alone does not establish current membership.
		return ErrTotalsPending
	}
	return nil
}
