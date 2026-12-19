import { WorkflowBoard } from "@/widgets/workflow-board";

export function WorkflowsPage() {
  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-3xl">Workflows</h1>
      <p className="-mt-3 text-sm text-gray-600 dark:text-gray-400">
        ผังขั้นตอนของแต่ละ Schedule เรียงตามลำดับที่รันจริง (step ถัดไปเริ่มเมื่อ step ก่อนหน้าสำเร็จ)
      </p>
      <WorkflowBoard />
    </div>
  );
}
