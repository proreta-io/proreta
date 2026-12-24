import { NotificationChannels } from "./Settings";

/** Notification channels of the projects the person sees and the channels shared by all projects. */
export default function Channels() {
  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-col gap-2 pt-6 sm:pt-10">
        <h1 className="text-headline leading-[1.1] font-semibold tracking-[-0.02em] sm:text-display">
          Notification channels
        </h1>
        <p className="max-w-[560px] text-muted-foreground">
          Slack channels Proreta posts to through Incoming Webhooks, Telegram chats a bot writes to,
          groups linked to the Telegram bot of this Proreta, and webhooks that receive a message of
          your own template. Each channel chooses its events and an optional reminder until an
          incident is acknowledged or resolved; a Slack channel also an optional mention for down
          alerts.
        </p>
      </div>
      <NotificationChannels />
    </section>
  );
}
