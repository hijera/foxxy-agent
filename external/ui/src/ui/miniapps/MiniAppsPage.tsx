import { useCallback, useEffect, useRef, useState } from "react";
import { useT } from "../i18n/I18nProvider";
import {
  getAuthoringSource,
  getMiniApp,
  getMiniAppDraft,
  getMiniAppRelease,
  getRun,
  listMiniApps,
  listRuns,
} from "./api";
import { DistillationWorkspace } from "./DistillationWorkspace";
import { MiniAppEditor } from "./MiniAppEditor";
import { MiniAppsCatalog } from "./MiniAppsCatalog";
import { MiniAppRunner } from "./MiniAppRunner";
import { savedMiniAppRun } from "./runMemory";
import { RunHistory } from "./RunHistory";
import type { MiniAppCatalogEntry, MiniAppDocument, MiniAppRun } from "./types";

export function MiniAppsPage(props: {
  selectedAppId?: string | null;
  sessionId?: string;
  sessionEligible?: boolean;
  onNavigate: (appId?: string | null) => void;
  onClose: () => void;
}) {
  const { t } = useT();
  const selectedId = (props.selectedAppId || "").trim();
  const selectionRef = useRef({ id: selectedId });
  if (selectionRef.current.id !== selectedId) {
    selectionRef.current = { id: selectedId };
  }
  const [apps, setApps] = useState<MiniAppCatalogEntry[]>([]);
  const [selected, setSelected] = useState<MiniAppDocument | null>(null);
  const [sourceEvidence, setSourceEvidence] = useState<Record<
    string,
    unknown
  > | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [distilling, setDistilling] = useState(false);
  const [running, setRunning] = useState<{
    app: MiniAppDocument;
    released: boolean;
    initialRun?: MiniAppRun | undefined;
  } | null>(null);
  const [runSelection, setRunSelection] = useState(0);
  const [runs, setRuns] = useState<MiniAppRun[]>([]);
  const [verifiedRevision, setVerifiedRevision] = useState<string | null>(null);
  const [validatedRevision, setValidatedRevision] = useState<string | null>(
    null,
  );
  const [sanitizedRevision, setSanitizedRevision] = useState<string | null>(
    null,
  );

  const loadApps = useCallback(async () => {
    setLoading(true);
    const result = await listMiniApps();
    if (result.ok) {
      setApps(result.data);
      setError(null);
    } else setError(result.message);
    setLoading(false);
  }, []);
  useEffect(() => {
    void loadApps();
  }, [loadApps]);

  const resetChecks = useCallback(() => {
    setVerifiedRevision(null);
    setValidatedRevision(null);
    setSanitizedRevision(null);
  }, []);

  useEffect(() => {
    setRunning(null);
    setSelected(null);
    setSourceEvidence(null);
    setRuns([]);
    resetChecks();
    const id = selectedId;
    if (!id) return;
    let cancelled = false;
    void (async () => {
      const result = await getMiniAppDraft(id);
      const fallback = result.ok ? result : await getMiniApp(id);
      if (!cancelled) {
        if (fallback.ok) {
          setSelected(fallback.data);
          setError(null);
          const [source, history] = await Promise.all([
            getAuthoringSource(id),
            listRuns(id),
          ]);
          if (!cancelled) {
            if (source.ok) setSourceEvidence(source.data);
            if (history.ok) setRuns(history.data);
            const saved = savedMiniAppRun(id);
            if (saved) {
              const restored = await getRun(saved);
              if (!cancelled && restored.ok && restored.data.app_id === id) {
                const version = restored.data.version;
                const release = version
                  ? await getMiniAppRelease(id, version)
                  : null;
                if (cancelled) return;
                if (release && !release.ok) {
                  setError(release.message);
                  return;
                }
                setRunning(
                  (current) =>
                    current ?? {
                      app: release?.data ?? fallback.data,
                      released: !!version,
                      initialRun: restored.data,
                    },
                );
              }
            }
          }
        } else setError(fallback.message);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [selectedId, resetChecks]);

  const open = (id: string) => props.onNavigate(id);
  const completeDistillation = (id?: string) => {
    setDistilling(false);
    void loadApps();
    if (id) props.onNavigate(id);
  };
  const canCreate = !!props.sessionId?.trim() && props.sessionEligible === true;
  const currentApp = selected?.id === selectedId ? selected : null;
  const currentSelection = selectionRef.current;
  const selectedCatalog = apps.find((app) => app.id === selectedId);
  // null rather than undefined: the editor prop is optional, and under
  // exactOptionalPropertyTypes an explicit undefined is not assignable to it.
  const releasedVersion =
    selectedCatalog?.state === "released"
      ? (selectedCatalog.version ?? null)
      : null;

  const runReleased = async () => {
    if (!currentApp || !releasedVersion) return;
    const id = currentApp.id;
    const version = releasedVersion;
    const result = await getMiniAppRelease(id, version);
    if (selectionRef.current !== currentSelection) return;
    if (result.ok) setRunning({ app: result.data, released: true });
    else setError(result.message);
  };

  const openHistoryRun = async (run: MiniAppRun) => {
    if (!currentApp || run.app_id !== currentApp.id) return;
    const id = currentApp.id;
    const release = run.version
      ? await getMiniAppRelease(id, run.version)
      : null;
    if (selectionRef.current !== currentSelection) return;
    if (release && !release.ok) {
      setError(release.message);
      return;
    }
    setRunSelection((current) => current + 1);
    setRunning({
      app: release?.ok ? release.data : currentApp,
      released: !!run.version,
      initialRun: run,
    });
  };

  if (distilling && props.sessionId)
    return (
      <main className="miniapps-page">
        <DistillationWorkspace
          sessionId={props.sessionId}
          onComplete={completeDistillation}
          onCancel={() => setDistilling(false)}
        />
      </main>
    );
  if (running && currentApp && running.app.id === currentApp.id)
    return (
      <main className="miniapps-page">
        <MiniAppRunner
          key={`${running.initialRun?.id || "new-run"}:${runSelection}`}
          app={running.app}
          released={running.released}
          initialRun={running.initialRun}
          onClose={() => setRunning(null)}
          onRepaired={(app) => {
            if (selectionRef.current !== currentSelection) return;
            setSelected(app);
            setRunning((current) =>
              current && !current.released ? { ...current, app } : current,
            );
            resetChecks();
          }}
          onCompleted={(run) => {
            if (selectionRef.current !== currentSelection) return;
            if (
              !running.released &&
              run.status === "succeeded" &&
              run.revision === currentApp.revision
            ) {
              setVerifiedRevision(currentApp.revision || null);
            }
            void listRuns(currentApp.id).then((history) => {
              if (history.ok && selectionRef.current === currentSelection)
                setRuns(history.data);
            });
          }}
        />
        <RunHistory
          runs={runs}
          onSelect={(run) => {
            void openHistoryRun(run);
          }}
        />
      </main>
    );

  return (
    <main className="miniapps-page" data-testid="miniapps-page">
      <div className="miniapps-page-header">
        <div>
          <p className="miniapps-eyebrow">{t("miniapps.eyebrow")}</p>
          <h1>{t("miniapps.title")}</h1>
          <p className="miniapps-lead">{t("miniapps.pageDescription")}</p>
        </div>
        <button
          type="button"
          className="miniapps-quiet"
          onClick={props.onClose}
        >
          {t("miniapps.close")}
        </button>
      </div>
      {selected && runs.length > 0 ? (
        <RunHistory
          runs={runs}
          onSelect={(run) => {
            void openHistoryRun(run);
          }}
        />
      ) : null}
      <div className="miniapps-layout">
        <MiniAppsCatalog
          apps={apps}
          selectedId={props.selectedAppId || null}
          loading={loading}
          error={error}
          canCreate={canCreate}
          onCreate={() => setDistilling(true)}
          onSelect={open}
        />
        {currentApp ? (
          <MiniAppEditor
            initial={currentApp}
            sourceEvidence={sourceEvidence}
            releasedVersion={releasedVersion}
            verifiedRevision={verifiedRevision}
            validatedRevision={validatedRevision}
            sanitizedRevision={sanitizedRevision}
            onValidated={(revision) => setValidatedRevision(revision)}
            onSanitized={(revision) => setSanitizedRevision(revision)}
            onChecksReset={resetChecks}
            onSaved={(app) => {
              if (selectionRef.current !== currentSelection) return;
              setSelected(app);
              if (app.state === "released" && app.version) {
                const releasedVersion = app.version;
                setApps((current) =>
                  current.map((entry) =>
                    entry.id === app.id
                      ? {
                          ...entry,
                          state: "released",
                          version: releasedVersion,
                        }
                      : entry,
                  ),
                );
              }
            }}
            onRun={(app, release) => setRunning({ app, released: release })}
            onRunReleased={() => void runReleased()}
          />
        ) : (
          <section className="miniapps-detail-empty">
            <strong>{t("miniapps.selectTitle")}</strong>
            <p>{t("miniapps.selectDescription")}</p>
          </section>
        )}
      </div>
    </main>
  );
}
