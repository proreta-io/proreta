import { useEffect, useRef, useState } from "react";
import { Alert } from "./ui";

interface TurnstileApi {
  render: (
    container: HTMLElement,
    options: {
      sitekey: string;
      theme: "dark";
      size: "flexible";
      callback: (token: string) => void;
      "expired-callback": () => void;
      "error-callback": () => boolean;
      "unsupported-callback": () => void;
    },
  ) => string | undefined;
  remove: (widgetId: string) => void;
}

declare global {
  interface Window {
    turnstile?: TurnstileApi;
  }
}

const SCRIPT_URL = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";

let loading: Promise<TurnstileApi> | undefined;

/** Loads Cloudflare's script once. After a failure the next call tries again. */
function loadTurnstile(): Promise<TurnstileApi> {
  if (window.turnstile) return Promise.resolve(window.turnstile);
  loading ??= new Promise<TurnstileApi>((resolve, reject) => {
    const script = document.createElement("script");
    script.src = SCRIPT_URL;
    script.async = true;
    const fail = () => {
      script.remove();
      loading = undefined;
      reject(new Error("The Turnstile script did not load"));
    };
    script.onload = () => (window.turnstile ? resolve(window.turnstile) : fail());
    // A content security policy without the Cloudflare origin ends here too.
    script.onerror = fail;
    document.head.append(script);
  });
  return loading;
}

/**
 * The Cloudflare Turnstile widget. A token works once: change the `key` for a new widget and a new
 * token. `onToken` must be stable; it gets undefined when the token expires or the widget goes away.
 * The theme is fixed because the sign-in screens are always dark.
 */
export default function Turnstile({
  siteKey,
  onToken,
}: {
  siteKey: string;
  onToken: (token: string | undefined) => void;
}) {
  const container = useRef<HTMLDivElement>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let gone = false;
    let remove: (() => void) | undefined;
    const fail = () => {
      onToken(undefined);
      setFailed(true);
    };
    loadTurnstile()
      .then((api) => {
        if (gone || !container.current) return;
        const id = api.render(container.current, {
          sitekey: siteKey,
          theme: "dark",
          size: "flexible",
          callback: (token) => {
            setFailed(false);
            onToken(token);
          },
          "expired-callback": () => onToken(undefined),
          // true: handled here. The widget keeps trying on its own.
          "error-callback": () => {
            fail();
            return true;
          },
          "unsupported-callback": fail,
        });
        if (id) remove = () => api.remove(id);
        else fail();
      })
      .catch(() => {
        if (!gone) fail();
      });
    return () => {
      gone = true;
      remove?.();
      onToken(undefined);
    };
  }, [siteKey, onToken]);

  return (
    <>
      {failed && (
        <Alert title="The human check did not load.">
          Allow challenges.cloudflare.com in your browser or content blocker, then reload the page.
        </Alert>
      )}
      <div ref={container} />
    </>
  );
}
