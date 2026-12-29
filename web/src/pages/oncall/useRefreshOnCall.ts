import { useQueryClient } from "@tanstack/react-query";
import { queryKeys } from "../../api/endpoints";

/** Refetches every view of the schedules: the list, one schedule, the dashboard and the projects. */
export function useRefreshOnCall() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: queryKeys.onCall });
}
