import { WorkflowBoard } from "@/widgets/workflow-board";

export function WorkflowsPage() {
  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-3xl">Workflows</h1>
      <p className="-mt-3 text-sm text-gray-600 dark:text-gray-400">
        ผังขั้นตอนของแต่ละ Schedule: step เริ่มเมื่อ step ที่มันรออยู่สำเร็จ (ไม่ได้กำหนด = รอ step ก่อนหน้า) และ step ที่ไม่ต้องรอกันรันพร้อมกัน
      </p>
      <WorkflowBoard />
    </div>
  );
}
