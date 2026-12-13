"""Task index shared by the Markdown guides and the offline desktop manual."""

CHAPTERS = {
    "A": ("startup", "Start, pair and run in the background"),
    "B": ("search", "Find and start downloads"),
    "C": ("transfers", "Inspect transfers and control jobs"),
    "D": ("receiving", "Receive files and choose destinations"),
    "E": ("desktop", "Use the tray and desktop settings"),
    "F": ("folders", "Transfer a folder or keep a shared folder in sync"),
    "downloads": ("downloads-cli", "Shell commands for downloading and mirroring"),
    "storage": ("destinations-cli", "Shell commands for receiver storage"),
    "sessions": ("sessions-cli", "Shell commands for folder sessions"),
    "hosts": ("peers-cli", "Shell commands for selecting and running peers"),
    "maintenance": ("maintenance-cli", "Shell commands for setup, checks and recovery"),
}


def section(topic):
    if topic[0] != "F":
        return topic[0]
    n = int(topic[1:])
    if n == 83:
        return "storage"
    if 84 <= n <= 91:
        return "hosts"
    if n <= 13 or 17 <= n <= 22 or n in (94, 95):
        return "F"
    for last, name in ((35, "downloads"), (45, "storage"), (59, "sessions"), (68, "hosts")):
        if n <= last:
            return name
    return "maintenance"


def instructions(entry):
    """Preserve the historical capture while explaining a changed key sequence."""
    for step in entry["steps"]:
        if step["key"] == "↑" and step["text"] == "Highlight Connection details.":
            yield {
                "key": "↑ × 2",
                "text": "Move past Setup wizard to Connection details. This older clip predates the new row and shows one press.",
            }
        else:
            yield step
