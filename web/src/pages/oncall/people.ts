import type { Member, OnCallPerson } from "../../api/endpoints";
import { personName } from "../../lib/onCall";
import { useMembers, useOrganizationPeople } from "../../lib/people";

/** "Anna Koval (anna@example.com)": the login tells two people with one name apart. */
const choiceLabel = (m: Pick<Member, "userId" | "login" | "displayName">) =>
  m.login && m.displayName.trim() ? `${m.displayName} (${m.login})` : (m.login ?? personName(m));

/** The people to choose from, a page at a time, and the name of anybody a schedule names. */
export function useOnCallPeople(known: OnCallPerson[], enabled: boolean) {
  const members = useMembers(useOrganizationPeople(), enabled);
  const items = members.data?.items ?? [];
  const name = (p: Pick<OnCallPerson, "userId" | "displayName">) =>
    p.displayName.trim() || items.find((m) => m.userId === p.userId)?.login || personName(p);
  return {
    members,
    choices: items.map((m) => ({ userId: m.userId, label: choiceLabel(m) })),
    name,
    nameOf: (userId: string) => {
      const found = [...known, ...items].find((p) => p.userId === userId);
      return name(found ?? { userId, displayName: "" });
    },
  };
}
