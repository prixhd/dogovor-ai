import { redirect } from "next/navigation";

// The cabinet's chat about norms is gone (client, 04.12); old links and
// bookmarks land in the AI section, which picks and drafts documents.
export default function ChatPage() {
  redirect("/ai");
}
