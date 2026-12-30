import { useQuery } from "@tanstack/react-query";
import { getPublicConfig, queryKeys } from "../api/endpoints";

function usePublicConfig() {
  return useQuery({
    queryKey: queryKeys.publicConfig,
    queryFn: getPublicConfig,
    staleTime: 5 * 60_000,
    refetchOnWindowFocus: false,
  }).data;
}

/**
 * Whether self-service registration is offered: undefined while the public config loads or when
 * it cannot be loaded, so callers show registration links only on an explicit true.
 */
export function useRegistrationEnabled(): boolean | undefined {
  return usePublicConfig()?.registrationEnabled;
}

/** The Turnstile site key, when registration without an invitation needs the human check. */
export function useTurnstileSiteKey(): string | undefined {
  return usePublicConfig()?.turnstileSiteKey;
}
