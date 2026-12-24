import { Button } from "../../components/ui";
import type { useOnCallPeople } from "./people";

/** The rest of the member list, for an organization with more than one page of people. */
export default function MorePeople({ people }: { people: ReturnType<typeof useOnCallPeople> }) {
  return (
    <div>
      <Button
        variant="ghost"
        size="small"
        disabled={people.members.isFetchingNextPage}
        onClick={() => void people.members.fetchNextPage()}
      >
        {people.members.isFetchingNextPage ? "Loading…" : "Load more people"}
      </Button>
    </div>
  );
}
