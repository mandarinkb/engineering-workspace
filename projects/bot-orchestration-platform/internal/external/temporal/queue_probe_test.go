package temporal_test

import (
	"context"
	"errors"
	"testing"

	enumspb "go.temporal.io/api/enums/v1"
	taskqueuepb "go.temporal.io/api/taskqueue/v1"
	"go.temporal.io/api/workflowservice/v1"

	"bop/internal/external/temporal"
)

type fakeDescriber struct {
	pollers   int
	err       error
	gotQueue  string
	gotType   enumspb.TaskQueueType
	callCount int
}

func (f *fakeDescriber) DescribeTaskQueue(_ context.Context, queue string, typ enumspb.TaskQueueType) (*workflowservice.DescribeTaskQueueResponse, error) {
	f.callCount++
	f.gotQueue, f.gotType = queue, typ
	if f.err != nil {
		return nil, f.err
	}
	resp := &workflowservice.DescribeTaskQueueResponse{}
	for i := 0; i < f.pollers; i++ {
		resp.Pollers = append(resp.Pollers, &taskqueuepb.PollerInfo{Identity: "w"})
	}
	return resp, nil
}

func TestQueueProbe_CountsActivityPollersOfTheQueue(t *testing.T) {
	d := &fakeDescriber{pollers: 3}
	n, err := temporal.NewQueueProbe(d).PollerCount(context.Background(), "report-queue")
	if err != nil || n != 3 {
		t.Fatalf("PollerCount = (%d, %v), want (3, nil)", n, err)
	}
	if d.gotQueue != "report-queue" || d.gotType != enumspb.TASK_QUEUE_TYPE_ACTIVITY {
		t.Errorf("asked %q as %v, want report-queue as the ACTIVITY queue (steps run as activities)", d.gotQueue, d.gotType)
	}
}

func TestQueueProbe_NoPollersIsZeroNotAnError(t *testing.T) {
	n, err := temporal.NewQueueProbe(&fakeDescriber{}).PollerCount(context.Background(), "q")
	if err != nil || n != 0 {
		t.Fatalf("PollerCount = (%d, %v), want (0, nil)", n, err)
	}
}

func TestQueueProbe_PropagatesErrors(t *testing.T) {
	if _, err := temporal.NewQueueProbe(&fakeDescriber{err: errors.New("unavailable")}).PollerCount(context.Background(), "q"); err == nil {
		t.Fatal("an error from Temporal must be returned so callers can treat availability as unknown")
	}
}
