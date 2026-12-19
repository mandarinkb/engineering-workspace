import { RunJobView } from "@/widgets/job-registry";

interface Props {
  params: Promise<{ name: string }>;
}

export async function RegistryRunPage({ params }: Props) {
  const name = decodeURIComponent((await params).name);
  return (
    <div className="flex flex-col gap-6">
      <h1 className="break-all text-3xl">
        รัน <span className="font-mono">{name}</span>
      </h1>
      <RunJobView name={name} />
    </div>
  );
}
