package temporal

import (
	"context"
	"fmt"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/workflowservice/v1"
)

// taskQueueDescriber คือส่วนของ client.Client ที่ QueueProbe ใช้ (ประกาศแคบๆ เพื่อทดสอบด้วย fake)
type taskQueueDescriber interface {
	DescribeTaskQueue(ctx context.Context, taskQueue string, taskQueueType enumspb.TaskQueueType) (*workflowservice.DescribeTaskQueueResponse, error)
}

// QueueProbe ตอบจำนวน worker ที่ดึงคิวหนึ่งอยู่ โดยถาม Temporal ว่ามี poller ของ "คิว activity" ในช่วงล่าสุดกี่ตัว
// (Step ของ Job ภายนอกรันเป็น activity ที่ถูกส่งเข้าคิวนั้น) implement jobdef.WorkerProbe
type QueueProbe struct {
	c taskQueueDescriber
}

// NewQueueProbe สร้างตัวถามจาก Temporal client (หรือ fake ที่มี DescribeTaskQueue)
func NewQueueProbe(c taskQueueDescriber) *QueueProbe {
	return &QueueProbe{c: c}
}

// PollerCount คืนจำนวน poller ของคิว activity ไม่มีเลยคือ 0 (ไม่ใช่ error) ถ้าถาม Temporal ไม่ได้คืน error
func (p *QueueProbe) PollerCount(ctx context.Context, taskQueue string) (int, error) {
	resp, err := p.c.DescribeTaskQueue(ctx, taskQueue, enumspb.TASK_QUEUE_TYPE_ACTIVITY)
	if err != nil {
		return 0, fmt.Errorf("describe task queue %q: %w", taskQueue, err)
	}
	return len(resp.GetPollers()), nil
}
