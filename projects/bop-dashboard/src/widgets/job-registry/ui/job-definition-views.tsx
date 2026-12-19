"use client";

import { useJobDefinition } from "@/entities/job-definition";
import { JobDefinitionForm, RunJobForm } from "@/features/job-definition-form";

// มุมมองที่โหลด Job ตามชื่อแล้วส่งให้ฟอร์ม (หน้าแก้ไขและหน้าสั่งรัน ใช้ชื่อจาก URL)
function useLoaded(name: string) {
  const q = useJobDefinition(name);
  if (q.isLoading) return { node: <p className="text-gray-500">กำลังโหลด...</p> };
  if (q.isError) return { node: <p className="text-red-600">โหลด Job ไม่สำเร็จ: {q.error.message}</p> };
  return { def: q.data! };
}

export function JobDefinitionEditView({ name }: { name: string }) {
  const { def, node } = useLoaded(name);
  // key ผูกกับเวลาแก้ล่าสุด เพื่อรีเซ็ตฟอร์มเมื่อข้อมูลฝั่ง server เปลี่ยน (ไม่ทับสิ่งที่พิมพ์ค้างโดยไม่จำเป็น)
  return def ? <JobDefinitionForm key={def.updated_at} initial={def} /> : node;
}

export function RunJobView({ name }: { name: string }) {
  const { def, node } = useLoaded(name);
  return def ? <RunJobForm definition={def} /> : node;
}
