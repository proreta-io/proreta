import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { listIdentities, queryKeys } from "../api/endpoints";
import { useAuth } from "../auth/AuthProvider";
import { PROVIDER_NAMES } from "../lib/oauth";
import { Alert, Button, buttonClass } from "./ui";

const KEY = "proreta.linkNoticeDismissed";

/**
 * Tells a user whose provider sign-in was just linked to an existing account that the account has a
 * password, which somebody else may know. Dismissed per user for the life of the tab.
 */
export default function LinkedAccountBanner() {
  const { session } = useAuth();
  const [dismissedFor, setDismissedFor] = useState(() => sessionStorage.getItem(KEY));
  const show = session?.linkedBySignIn === true && dismissedFor !== session.user.id;
  const identities = useQuery({
    queryKey: queryKeys.identities,
    queryFn: listIdentities,
    enabled: show,
  });
  if (!show || identities.isPending) return null;
  // Without password sign-in there is no password to set. A failed request still shows the notice.
  if (identities.data && !(identities.data.passwordSet && identities.data.passwordLoginEnabled)) {
    return null;
  }
  const only = identities.data?.items.length === 1 ? identities.data.items[0] : undefined;
  const dismiss = () => {
    sessionStorage.setItem(KEY, session.user.id);
    setDismissedFor(session.user.id);
  };
  return (
    <div className="pt-4">
      <Alert
        tone="warning"
        title={`You signed in with ${only ? PROVIDER_NAMES[only.provider] : "a provider"}.`}
        action={
          <div className="flex items-center gap-2 max-sm:w-full">
            <Link to="/profile" className={buttonClass("secondary", "small")}>
              Change password
            </Link>
            <Button variant="ghost" size="small" onClick={dismiss}>
              Dismiss
            </Button>
          </div>
        }
      >
        This account already existed with a password. If this was not you, set a new password.
      </Alert>
    </div>
  );
}
