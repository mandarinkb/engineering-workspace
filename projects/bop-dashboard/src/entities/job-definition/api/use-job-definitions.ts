import { useQuery } from "@tanstack/react-query";

import { apiClient, LIST_REFETCH_INTERVAL_MS } from "@/shared/api";
import type { JobDefinition } from "../model/types";

// รายการ Job ในทะเบียนพร้อมสถานะ worker รีเฟรชเองตามช่วงเดียวกับรายการอื่น (backend แคชผลถาม Temporal 10 วินาที)
export function useJobDefinitions() {
  return useQuery({
    queryKey: ["job-definitions"],
    queryFn: () => apiClient<JobDefinition[]>("/job-definitions"),
    refetchInterval: LIST_REFETCH_INTERVAL_MS,
  });
}

export function useJobDefinition(name: string) {
  return useQuery({
    queryKey: ["job-definitions", name],
    queryFn: () => apiClient<JobDefinition>(`/job-definitions/${encodeURIComponent(name)}`),
  });
}
