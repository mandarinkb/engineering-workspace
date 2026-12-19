import { useMutation, useQueryClient } from "@tanstack/react-query";

import { apiClient } from "@/shared/api";
import type { JobDefinition, PutJobDefinitionBody, RunJobBody, RunJobResult } from "@/entities/job-definition";

const path = (name: string) => `/job-definitions/${encodeURIComponent(name)}`;

// เพิ่มหรือแก้ Job ในทะเบียน (PUT แทนที่ทั้งก้อน: 201 สร้างใหม่ 200 แก้ของเดิม)
export function useSaveJobDefinition() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ name, body }: { name: string; body: PutJobDefinitionBody }) =>
      apiClient<JobDefinition>(path(name), { method: "PUT", body }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["job-definitions"] }),
  });
}

export function useDeleteJobDefinition() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => apiClient<void>(path(name), { method: "DELETE" }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["job-definitions"] }),
  });
}

// สั่งรัน Job หนึ่งครั้ง — force=true ข้ามการปฏิเสธเมื่อไม่มี worker ดึงคิวอยู่ (backend ตอบ 409 ถ้าไม่ force)
export function useRunJobDefinition() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ name, body, force }: { name: string; body: RunJobBody; force?: boolean }) =>
      apiClient<RunJobResult>(`${path(name)}/runs${force ? "?force=true" : ""}`, { method: "POST", body }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["workflow-runs"] }),
  });
}
