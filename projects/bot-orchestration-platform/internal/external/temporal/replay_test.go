package temporal_test

import (
	"testing"

	"go.temporal.io/sdk/worker"

	"bop/internal/external/temporal"
)

// TestExecute_ReplaysHistoriesRecordedBeforeStepDependencies เป็นด่านป้องกัน non-determinism ของ
// Execute (ดู docs/specs/step-dependencies.md): history สองไฟล์ใน testdata/ บันทึกจาก Workflow Run
// จริงบน Mini PC ที่รันด้วยโค้ดก่อนเพิ่ม depends_on (สายตรง 3 Step สำเร็จหมด, และสายตรง 3 Step ที่
// Step กลางล้มเหลวหลังครบ 3 Attempt) ถ้าแก้ Execute จน replay history เหล่านี้ไม่ได้ แปลว่า Run ที่ค้าง
// อยู่ตอน deploy จะพัง ต้องแก้ด้วย workflow.GetVersion ไม่ใช่แก้ไฟล์ history ให้ผ่าน
func TestExecute_ReplaysHistoriesRecordedBeforeStepDependencies(t *testing.T) {
	for _, name := range []string{"history_linear_ok.json", "history_linear_fail.json"} {
		t.Run(name, func(t *testing.T) {
			replayer := worker.NewWorkflowReplayer()
			replayer.RegisterWorkflow(temporal.Execute)
			// activity ไม่ถูกรันตอน replay (ผลลัพธ์มาจาก history) จึงไม่ต้อง register
			if err := replayer.ReplayWorkflowHistoryFromJSONFile(nil, "testdata/"+name); err != nil {
				t.Fatalf("replay %s: %v", name, err)
			}
		})
	}
}
