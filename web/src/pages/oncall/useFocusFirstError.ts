import { useEffect, useRef } from "react";

/**
 * Moves the focus to the first problem of a form after a submit: the person continues there. Set
 * `quiet` before an edit clears some of the errors, so that it does not take the focus away.
 */
export function useFocusFirstError(errors: Record<string, string>) {
  const form = useRef<HTMLFormElement>(null);
  const quiet = useRef(false);
  useEffect(() => {
    if (!quiet.current && Object.keys(errors).length > 0)
      form.current?.querySelector<HTMLElement>('[aria-invalid="true"], [data-form-error]')?.focus();
    quiet.current = false;
  }, [errors]);
  return { form, quiet };
}
