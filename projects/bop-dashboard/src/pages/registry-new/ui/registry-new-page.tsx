import { JobDefinitionForm } from "@/features/job-definition-form";

export function RegistryNewPage() {
  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-3xl">เพิ่ม Job ในทะเบียน</h1>
      <JobDefinitionForm />
    </div>
  );
}
