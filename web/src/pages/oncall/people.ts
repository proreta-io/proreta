import type { Member, OnCallPerson } from "../../api/endpoints";
import { personName } from "../../lib/onCall";
import { useMembers, useOrganizationPeople } from "../../lib/people";
import { useOnCallContacts } from "./contacts";

/** "Anna Koval (anna@example.com)": the login tells two people with one name apart. */
const choiceLabel = (m: Pick<Member, "userId" | "login" | "displayName">) =>
  m.login && m.displayName.trim() ? `${m.displayName} (${m.login})` : (m.login ?? personName(m));

/** The people to choose from, a page at a time, and the name of anybody a schedule names. */
export function useOnCallPeople(known: OnCallPerson[], enabled: boolean) {
  const members = useMembers(useOrganizationPeople(), enabled);
  const contacts = useOnCallContacts();
  const items = members.data?.items ?? [];
  const name = (p: Pick<OnCallPerson, "userId" | "displayName">) =>
    p.displayName.trim() || items.find((m) => m.userId === p.userId)?.login || personName(p);
  return {
    members,
    contacts,
    choices: items.map((m) => {
      const connected = contacts.hasTelegram(m.userId);
      const status = connected ? "Telegram connected" : "no Telegram";
      return {
        userId: m.userId,
        label: connected === undefined ? choiceLabel(m) : `${choiceLabel(m)}, ${status}`,
      };
    }),
    name,
    nameOf: (userId: string) => {
      const found = [...known, ...items].find((p) => p.userId === userId);
      return name(found ?? { userId, displayName: "" });
    },
  };
}
