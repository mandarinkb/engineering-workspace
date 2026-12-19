import { JobDefinitionEditView } from "@/widgets/job-registry";

interface Props {
  params: Promise<{ name: string }>; // Next.js 15: params เป็น Promise เสมอ ต้อง await
}

export async function RegistryEditPage({ params }: Props) {
  const name = decodeURIComponent((await params).name);
  return (
    <div className="flex flex-col gap-6">
      <h1 className="break-all font-mono text-3xl">แก้ไข {name}</h1>
      <JobDefinitionEditView name={name} />
    </div>
  );
}
