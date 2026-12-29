import { useMutation, useQuery } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  ApiError,
  NO_PASSWORD_PROBLEM_TYPE,
  PASSWORD_LOGIN_DISABLED_PROBLEM_TYPE,
} from "../api/client";
import { deleteAccount, getAccountDeletion, listIdentities, queryKeys } from "../api/endpoints";
import { useAuth } from "../auth/AuthProvider";
import { passwordChangeErrors } from "../components/ChangePasswordForm";
import { Button, ConfirmDialog, ErrorState, Field, Input, Loading } from "../components/ui";

const SIGN_IN_AGAIN =
  "Sign out, sign in with your provider again and delete the account within 10 minutes.";

function deletionErrors(err: unknown): { password?: string; general?: string } {
  if (
    err instanceof ApiError &&
    (err.type === NO_PASSWORD_PROBLEM_TYPE || err.type === PASSWORD_LOGIN_DISABLED_PROBLEM_TYPE)
  ) {
    return { general: SIGN_IN_AGAIN };
  }
  const { fields, general } = passwordChangeErrors(err);
  return { password: fields.current, general };
}

/** The user deletes their own account, together with the organizations nobody else belongs to. */
export default function DeleteAccount() {
  const auth = useAuth();
  const navigate = useNavigate();
  const deletion = useQuery({
    queryKey: queryKeys.accountDeletion,
    queryFn: getAccountDeletion,
    staleTime: 0,
  });
  const identities = useQuery({ queryKey: queryKeys.identities, queryFn: listIdentities });
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState("");
  // Set when the server asks for the password after all: the time after the sign-in ran out.
  const [expired, setExpired] = useState(false);
  const [errors, setErrors] = useState<{ password?: string; general?: string }>({});
  const field = useRef<HTMLInputElement>(null);
  const askPassword = expired || auth.session?.currentPasswordRequired !== false;

  const remove = useMutation({
    mutationFn: (organizationIds: string[]) =>
      deleteAccount(askPassword ? password : undefined, organizationIds),
    onSuccess: () => {
      auth.endSession();
      void navigate("/login", { replace: true });
    },
    onError: (err) => {
      const found = deletionErrors(err);
      if (found.password) setExpired(true);
      setErrors(found);
      field.current?.focus();
      // The organizations may have changed since they were shown.
      void deletion.refetch();
    },
  });

  if (auth.session?.user.isPlatformAdmin) {
    return (
      <p className="max-w-[60ch] text-muted-foreground">
        You are a platform admin. The account of a platform admin cannot be deleted.
      </p>
    );
  }
  if (deletion.isPending || identities.isPending) {
    return <Loading label="Loading what the deletion affects…" />;
  }
  if (!deletion.data || !identities.data) {
    return (
      <ErrorState
        variant="section"
        title="Cannot load what the deletion affects."
        onRetry={() => {
          void deletion.refetch();
          void identities.refetch();
        }}
      />
    );
  }

  const blocking = deletion.data.organizations.filter((o) => o.needsOwner);
  const closing = deletion.data.organizations.filter((o) => !o.needsOwner);
  if (blocking.length > 0) {
    return (
      <div className="flex max-w-[60ch] flex-col gap-2 text-muted-foreground">
        <p>
          You cannot delete your account yet. You are the only active owner of these organizations.
          Make another member an owner, or remove the other people first. The default organization
          always needs another owner.
        </p>
        <Names label="Organizations that need another owner" items={blocking} />
      </div>
    );
  }
  const passwordUsable = identities.data.passwordSet && identities.data.passwordLoginEnabled;
  if (askPassword && !passwordUsable) {
    return (
      <p className="max-w-[60ch] text-muted-foreground">
        To delete your account, confirm that it is you. {SIGN_IN_AGAIN}
      </p>
    );
  }

  return (
    <>
      <p className="max-w-[60ch] text-muted-foreground">
        You lose access to every organization. An organization that nobody else belongs to closes
        with your account.
      </p>
      <Button
        variant="ghost-destructive"
        className="self-start"
        onClick={() => {
          setPassword("");
          setErrors({});
          setOpen(true);
          void deletion.refetch();
        }}
      >
        Delete account
      </Button>
      {open && (
        <ConfirmDialog
          title="Delete your account?"
          confirmLabel="Delete account"
          busy={remove.isPending}
          initialFocus={askPassword ? field : undefined}
          onCancel={() => setOpen(false)}
          onConfirm={() => {
            if (askPassword && password === "") {
              setErrors({ password: "Enter your current password" });
              field.current?.focus();
              return;
            }
            setErrors({});
            remove.mutate(closing.map((o) => o.id));
          }}
        >
          <p>
            You cannot undo this. You are signed out everywhere, your API tokens and open
            invitations stop working, and you leave every organization.
          </p>
          {closing.length > 0 && (
            <>
              <p>
                Nobody else belongs to these organizations, so they close too. Proreta stops
                checking their monitors and sends no more alerts for them.
              </p>
              <Names label="Organizations that close" items={closing} />
            </>
          )}
          {askPassword && (
            <Field label="Your current password" error={errors.password}>
              {(control) => (
                <Input
                  {...control}
                  ref={field}
                  type="password"
                  autoComplete="current-password"
                  required
                  readOnly={remove.isPending}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
              )}
            </Field>
          )}
          {errors.general && (
            <p role="alert" className="text-caption text-down">
              {errors.general}
            </p>
          )}
        </ConfirmDialog>
      )}
    </>
  );
}

function Names({ label, items }: { label: string; items: { id: string; name: string }[] }) {
  return (
    <ul aria-label={label} className="list-disc pl-5 text-foreground">
      {items.map((o) => (
        <li key={o.id} className="break-words">
          {o.name}
        </li>
      ))}
    </ul>
  );
}
