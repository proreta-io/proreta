import { useMutation } from "@tanstack/react-query";
import { ApiError, errorMessage } from "../api/client";
import { resendEmailVerification } from "../api/endpoints";
import { useAuth } from "../auth/AuthProvider";
import { formatDuration } from "../lib/format";
import { useEmailVerificationEnabled } from "../lib/oauth";
import { useToast } from "./Toasts";
import { Alert, Button } from "./ui";

/**
 * Asks a signed-in user to verify their email address. Shown only when the platform admin turned
 * verification on and the login is an address that was not verified (the platform admin's login is never
 * one). A reminder with a way to get the link again; when the platform admin requires a verified email
 * it says what is blocked.
 */
export default function VerifyEmailBanner() {
  const auth = useAuth();
  const verificationEnabled = useEmailVerificationEnabled();
  const toast = useToast();
  const resend = useMutation({
    mutationFn: resendEmailVerification,
    onSuccess: () => toast("Verification email sent. Check your inbox."),
    onError: (err) => {
      if (err instanceof ApiError && err.status === 429) {
        toast(
          err.retryAfter
            ? `Too many requests. Try again in ${formatDuration(err.retryAfter)}.`
            : "Too many requests. Try again later.",
          "error",
        );
      } else {
        toast(errorMessage(err), "error");
      }
    },
  });
  const user = auth.session?.user;
  const required = auth.session?.emailVerificationRequired;
  if (
    !verificationEnabled ||
    !user ||
    user.isSystemAdmin ||
    user.emailVerified ||
    !user.login.includes("@")
  ) {
    return null;
  }
  return (
    <div className="pt-4">
      <Alert
        tone="warning"
        title={required ? "Verify your email address." : "Your email address is not verified."}
        action={
          <Button
            variant="secondary"
            size="small"
            disabled={resend.isPending}
            onClick={() => resend.mutate()}
          >
            {required ? "Send the link again" : "Send verification email"}
          </Button>
        }
      >
        {required
          ? `Until you open the link that we sent to ${user.login}, you cannot create monitors, notification channels or invitations.`
          : `We will send a link to ${user.login}. Opening it is all it takes.`}
      </Alert>
    </div>
  );
}
