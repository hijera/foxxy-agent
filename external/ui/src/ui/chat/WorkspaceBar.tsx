import type { ReactNode } from "react";
import { useT } from "../i18n/I18nProvider";
import { getLocale } from "../i18n/i18n";
import { hasEdits, type WorkingCopy } from "../changes/workingCopy";
import {
  BRANCH_CHARS,
  folderChipLabel,
  middleTruncate,
  svnBranchLabel,
  type WorkspaceBranchFetch,
  type WorkspaceContext,
} from "./workspaceContext";
import { FitMiddleText } from "./FitMiddleText";
import { BranchIcon, FolderIcon } from "./workspaceIcons";
import { WorkspaceChips } from "./WorkspaceChips";

export { middleTruncate } from "./workspaceContext";

/** What the plate needs to offer the folder, the branch and the worktree as a choice. */
export type WorkspacePick = {
  worktreePref: boolean;
  onPickFolder: (path: string) => void;
  onPickBranch: (branch: string, worktree: boolean, remoteRef?: string) => void;
  onWorktreeToggle: () => void;
  /** Fetches the remotes while the branch list shows (see WorkspaceChips). */
  onRefreshBranches?: (() => Promise<WorkspaceBranchFetch | null>) | undefined;
  /** The menus open upward from a docked composer, downward on the start screen. */
  opensUp: boolean;
  svnFolderPref?: boolean;
  onPickSvnBranch?: (branch: string, separateFolder: boolean) => void;
  onSvnFolderToggle?: () => void;
};

/**
 * The plate over the composer, joined to the top of the composer card: where
 * the chat works. Before the chat starts (`pick`) that is still a choice - the
 * folder and the branch are buttons that open their menus and the worktree a
 * checkbox (WorkspaceChips), the branch and the worktree only in a git
 * repository. Once the chat runs it is a fact: the repository, its branch -
 * with a tooltip naming the worktree when the chat runs in a linked one. The
 * goal mark of a session with a goal (`goal`, the composer's) stands left of
 * git's change count.
 */
export function WorkspaceBar(props: {
  context: WorkspaceContext;
  workingCopy?: WorkingCopy | undefined;
  onOpenEdits?: (() => void) | undefined;
  pick?: WorkspacePick | undefined;
  onNewChatInWorkspace?: ((path: string) => void) | undefined;
  goal?: ReactNode;
}) {
  const { t, tp } = useT();
  const ctx = props.context;
  const branch = ctx.branch || t("workspace.detached");
  const copy = props.workingCopy;
  const showEdits =
    !props.pick && !!copy && !!props.onOpenEdits && hasEdits(copy);
  const totals = copy?.changes.totals;
  const number = new Intl.NumberFormat(getLocale());

  return (
    <div
      className={`workspace-bar${props.pick || props.onNewChatInWorkspace ? " workspace-bar--pick" : ""}`}
      role="group"
      aria-label={t("workspaceBar.label")}
      data-testid="workspace-bar"
    >
      {props.pick ? (
        <WorkspaceChips
          context={ctx}
          worktreePref={props.pick.worktreePref}
          onPickFolder={props.pick.onPickFolder}
          onPickBranch={props.pick.onPickBranch}
          onWorktreeToggle={props.pick.onWorktreeToggle}
          {...(props.pick.onRefreshBranches
            ? { onRefreshBranches: props.pick.onRefreshBranches }
            : {})}
          opensUp={props.pick.opensUp}
          locked={false}
          svnFolderPref={props.pick.svnFolderPref ?? false}
          onPickSvnBranch={props.pick.onPickSvnBranch ?? (() => {})}
          onSvnFolderToggle={props.pick.onSvnFolderToggle ?? (() => {})}
        />
      ) : (
        <>
          {props.onNewChatInWorkspace ? (
            <WorkspaceChips
              context={ctx}
              newChat
              opensUp
              onPickFolder={props.onNewChatInWorkspace}
            />
          ) : (
            <span
              className="workspace-bar-item workspace-bar-repo"
              title={ctx.path}
              data-testid="workspace-bar-repo"
            >
              <FolderIcon />
              <span className="workspace-bar-text">{folderChipLabel(ctx)}</span>
            </span>
          )}
          {ctx.is_git_repo ? (
            <span
              className="workspace-bar-item workspace-bar-branch"
              title={
                ctx.is_worktree
                  ? t("workspaceBar.worktreeTitle", { path: ctx.path, branch })
                  : t("workspaceBar.branchTitle", { branch })
              }
              data-testid="workspace-bar-branch"
            >
              <BranchIcon worktree={ctx.is_worktree === true} />
              <FitMiddleText className="workspace-bar-text" text={branch} />
            </span>
          ) : null}
          {ctx.is_svn_repo ? (
            <span
              className="workspace-bar-item"
              title={ctx.svn?.url || ctx.path}
            >
              <BranchIcon />
              <span className="workspace-bar-text">
                {middleTruncate(
                  svnBranchLabel(ctx, t("composer.workspace.svnWorkingCopy")),
                  BRANCH_CHARS,
                )}
              </span>
            </span>
          ) : null}
        </>
      )}
      {props.goal}
      {showEdits && totals ? (
        <button
          type="button"
          className="workspace-bar-edits"
          aria-label={tp("workspaceBar.editsLabel", totals.files)}
          title={tp("workspaceBar.editsLabel", totals.files)}
          data-testid="workspace-bar-edits"
          onClick={() => props.onOpenEdits?.()}
        >
          <span className="changes-add">
            {"+" + number.format(totals.additions)}
          </span>
          <span className="changes-del">
            {"−" + number.format(totals.deletions)}
          </span>
        </button>
      ) : null}
    </div>
  );
}
