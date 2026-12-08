package tracker

import (
	"cmp"
	"context"
	"slices"
)

// Board is a sprint's requirements grouped by derived status: the live
// sprint board.
type Board struct {
	Sprint   Sprint
	Waiting  []RequirementItem
	Failed   []RequirementItem
	Verified []RequirementItem
}

// Total is the number of requirements on the board.
func (b Board) Total() int {
	return len(b.Waiting) + len(b.Failed) + len(b.Verified)
}

// Board groups a sprint's requirements by their status. Every member may
// read it. The status is derived on each call, so a result QA records shows
// on the next read.
func (s *Service) Board(ctx context.Context, actor Actor, projectID, sprintID int64) (Board, error) {
	detail, err := s.Sprint(ctx, actor, projectID, sprintID)
	if err != nil {
		return Board{}, err
	}

	board := Board{
		Sprint:   detail.Sprint,
		Waiting:  make([]RequirementItem, 0),
		Failed:   make([]RequirementItem, 0),
		Verified: make([]RequirementItem, 0),
	}
	for _, item := range detail.Requirements {
		switch item.Status {
		case RequirementFailed:
			board.Failed = append(board.Failed, item)
		case RequirementVerified:
			board.Verified = append(board.Verified, item)
		default:
			board.Waiting = append(board.Waiting, item)
		}
	}
	return board, nil
}

// CurrentSprint picks the sprint the project board opens on: the active
// sprint, or else the newest one. ok is false when the project has no
// sprints.
func (s *Service) CurrentSprint(ctx context.Context, actor Actor, projectID int64) (sprint Sprint, ok bool, err error) {
	if _, _, err = s.membership(ctx, actor, projectID); err != nil {
		return Sprint{}, false, err
	}
	sprints, err := s.store.Sprints(ctx, projectID)
	if err != nil {
		return Sprint{}, false, err
	}
	if len(sprints) == 0 {
		return Sprint{}, false, nil
	}
	if i := slices.IndexFunc(sprints, func(sp Sprint) bool { return sp.State == SprintActive }); i >= 0 {
		return sprints[i], true, nil
	}
	return slices.MaxFunc(sprints, func(a, b Sprint) int { return cmp.Compare(a.Seq, b.Seq) }), true, nil
}
