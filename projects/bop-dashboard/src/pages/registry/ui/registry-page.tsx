import Link from "next/link";

import { JobRegistryTable } from "@/widgets/job-registry";

export function RegistryPage() {
  return (
    <div className="flex flex-col gap-6">
      <div className="flex items-center justify-between">
        <h1 className="text-3xl">Job Registry</h1>
        <Link href="/registry/new" className="btn-primary px-4 py-2 text-sm">
          + เพิ่ม Job
        </Link>
      </div>
      <p className="-mt-3 text-sm text-gray-600 dark:text-gray-400">
        งานที่ deploy เป็น container แยกจาก BOP ลงทะเบียนที่นี่แล้วสั่งรันครั้งเดียว ใส่เป็น Step ใน workflow หรือตั้ง Schedule ได้ผ่าน BOP
        โดยไม่ต้อง deploy BOP ใหม่
      </p>
      <JobRegistryTable />
    </div>
  );
}
