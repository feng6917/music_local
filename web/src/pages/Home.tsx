import { useCallback, useEffect, useMemo, useRef, useState, type MouseEvent } from "react";
import type { ChangeEvent, CSSProperties } from "react";
import type { Track } from "../api";
import { apiDelete, apiGet, apiPost, streamURL } from "../api";

type Scope = "all" | "liked";
type Order = "sequential" | "random";

export function Home() {
  const [err, setErr] = useState<string | null>(null);
  const [scope, setScope] = useState<Scope>("all");
  const [order, setOrder] = useState<Order>("sequential");
  const [tagFilter, setTagFilter] = useState("");
  const [knownTags, setKnownTags] = useState<string[]>([]);
  const [queue, setQueue] = useState<number[]>([]);
  const [qi, setQi] = useState(0);
  const [current, setCurrent] = useState<Track | null>(null);
  const audioRef = useRef<HTMLAudioElement>(null);
  const [showQueue, setShowQueue] = useState(false);
  const [queueTracks, setQueueTracks] = useState<Record<number, Track>>({});
  const [likePending, setLikePending] = useState(false);
  const currentIDRef = useRef<number | undefined>(undefined);
  const playingIDRef = useRef<number | undefined>(undefined);
  const [isPlaying, setIsPlaying] = useState(false);
  const [curTime, setCurTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [volume, setVolume] = useState(1);
  const lastVolumeRef = useRef(1);
  const [showVolumePopover, setShowVolumePopover] = useState(false);
  const volumeWrapRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    apiGet<{ tags: string[] }>("/api/tags")
      .then((r) => {
        setKnownTags(Array.isArray(r.tags) ? r.tags : []);
      })
      .catch(() => setKnownTags([]));
  }, []);

  useEffect(() => {
    currentIDRef.current = current?.id;
  }, [current?.id]);

  const onEnded = useCallback(() => {
    if (queue.length === 0) return;
    setQi((i) => (i + 1) % queue.length);
  }, [queue.length]);

  useEffect(() => {
    const el = audioRef.current;
    if (!el) return;
    const onPlay = () => setIsPlaying(true);
    const onPause = () => setIsPlaying(false);
    const onTime = () => setCurTime(el.currentTime || 0);
    const onMeta = () => setDuration(el.duration || 0);
    const onEndedLocal = () => {
      setIsPlaying(false);
      onEnded();
    };
    el.addEventListener("play", onPlay);
    el.addEventListener("pause", onPause);
    el.addEventListener("timeupdate", onTime);
    el.addEventListener("loadedmetadata", onMeta);
    el.addEventListener("durationchange", onMeta);
    el.addEventListener("ended", onEndedLocal);
    return () => {
      el.removeEventListener("play", onPlay);
      el.removeEventListener("pause", onPause);
      el.removeEventListener("timeupdate", onTime);
      el.removeEventListener("loadedmetadata", onMeta);
      el.removeEventListener("durationchange", onMeta);
      el.removeEventListener("ended", onEndedLocal);
    };
  }, [onEnded]);

  useEffect(() => {
    const el = audioRef.current;
    if (!el) return;
    const v = Math.min(1, Math.max(0, volume));
    el.volume = v;
    el.muted = v === 0;
  }, [volume]);

  const onVolumeSlider = useCallback((next: number) => {
    const v = Math.min(1, Math.max(0, next));
    setVolume(v);
    if (v > 0) lastVolumeRef.current = v;
  }, []);

  useEffect(() => {
    if (!showVolumePopover) return;
    const onDoc = (e: MouseEvent) => {
      if (volumeWrapRef.current && !volumeWrapRef.current.contains(e.target as Node)) {
        setShowVolumePopover(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setShowVolumePopover(false);
    };
    document.addEventListener("mousedown", onDoc);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDoc);
      document.removeEventListener("keydown", onKey);
    };
  }, [showVolumePopover]);

  const loadPlaylist = useCallback(async (preferID?: number) => {
    setErr(null);
    try {
      const u = new URL("/api/playlist", window.location.origin);
      u.searchParams.set("scope", scope);
      u.searchParams.set("order", order);
      u.searchParams.set("embed", "tracks");
      if (tagFilter) u.searchParams.set("tag", tagFilter);
      const r = await apiGet<{ trackIds: number[]; tracks?: Track[] }>(u.pathname + u.search);
      const ids = Array.isArray(r.trackIds) ? r.trackIds : [];
      const nextMap: Record<number, Track> = {};
      if (Array.isArray(r.tracks)) {
        for (const t of r.tracks) {
          nextMap[t.id] = t;
        }
      }
      setQueueTracks(nextMap);
      setQueue(ids);
      if (ids.length === 0) {
        setQi(0);
        setCurrent(null);
        return;
      }
      const pid = preferID ?? currentIDRef.current;
      const idx = pid ? ids.indexOf(pid) : -1;
      setQi(idx >= 0 ? idx : 0);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "歌单加载失败");
      setQueue([]);
      setQueueTracks({});
      setQi(0);
      setCurrent(null);
    }
  }, [scope, order, tagFilter]);

  useEffect(() => {
    void loadPlaylist(undefined);
  }, [loadPlaylist]);

  useEffect(() => {
    if (queue.length === 0) {
      setCurrent(null);
      return;
    }
    const safeIdx = qi >= 0 && qi < queue.length ? qi : 0;
    if (safeIdx !== qi) setQi(safeIdx);
    const id = queue[safeIdx];
    const cached = queueTracks[id];
    if (cached) {
      setCurrent(cached);
      return;
    }
    let cancelled = false;
    (async () => {
      try {
        const t = await apiGet<Track>(`/api/tracks/${id}`);
        if (!cancelled) {
          setCurrent(t);
          setQueueTracks((m) => ({ ...m, [t.id]: t }));
        }
      } catch (e) {
        if (!cancelled) {
          setErr(e instanceof Error ? e.message : "加载曲目失败");
          setCurrent(null);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [qi, queue, queueTracks]);

  // 仅在曲目 ID 变化时切换音频源；避免“点喜欢”导致重置播放进度
  useEffect(() => {
    const el = audioRef.current;
    const id = current?.id;
    if (!el || !id) return;
    if (playingIDRef.current === id) return;
    playingIDRef.current = id;
    setCurTime(0);
    el.src = streamURL(id);
    void el.play().catch(() => {});
  }, [current?.id]);

  const togglePlay = useCallback(async () => {
    const el = audioRef.current;
    if (!el || !current) return;
    try {
      if (el.paused) {
        await el.play();
      } else {
        el.pause();
      }
    } catch {
      // ignore
    }
  }, [current]);

  const prevTrack = useCallback(() => {
    if (queue.length === 0) return;
    setQi((i) => (i - 1 + queue.length) % queue.length);
  }, [queue.length]);

  const nextTrack = useCallback(() => {
    if (queue.length === 0) return;
    setQi((i) => (i + 1) % queue.length);
  }, [queue.length]);

  const toggleOrder = useCallback(() => {
    setOrder((o) => (o === "sequential" ? "random" : "sequential"));
  }, []);

  const seekTo = useCallback((t: number) => {
    const el = audioRef.current;
    if (!el) return;
    el.currentTime = Math.max(0, Math.min(t, el.duration || 0));
    setCurTime(el.currentTime || 0);
  }, []);

  const fmt = useCallback((s: number) => {
    if (!Number.isFinite(s) || s <= 0) return "0:00";
    const m = Math.floor(s / 60);
    const ss = Math.floor(s % 60);
    return `${m}:${String(ss).padStart(2, "0")}`;
  }, []);

  const orderIcon = useMemo(() => {
    // repeat icon for sequential, shuffle icon for random
    if (order === "random") return "shuffle";
    return "repeat";
  }, [order]);

  async function toggleCurrentLike() {
    if (!current || likePending) return;
    setErr(null);
    const prev = current;
    const next = { ...prev, liked: !prev.liked };

    // optimistic UI
    setCurrent(next);
    if (showQueue) {
      setQueueTracks((m) => (m[prev.id] ? { ...m, [prev.id]: { ...m[prev.id], liked: next.liked } } : m));
    }

    setLikePending(true);
    try {
      if (prev.liked) {
        await apiDelete(`/api/tracks/${prev.id}/like`);
      } else {
        await apiPost(`/api/tracks/${prev.id}/like`);
      }
      // 回读一次，确保“喜欢”确实落库（否则 UI 会与服务端不一致）
      const synced = await apiGet<Track>(`/api/tracks/${prev.id}`);
      setCurrent((c) => {
        if (c && c.id === synced.id) return { ...c, liked: synced.liked, tag: synced.tag };
        return synced;
      });
      if (showQueue) {
        setQueueTracks((m) => (m[prev.id] ? { ...m, [prev.id]: { ...m[prev.id], liked: synced.liked } } : m));
      }
      if (synced.liked !== next.liked) {
        setErr("喜欢操作未生效：请确认已登录且后端正常运行");
      }
      // 如果在“我喜欢的”范围，取消喜欢可能会把当前曲目移出队列；刷新并尽量保持当前。
      if (scope === "liked") {
        await loadPlaylist(prev.id);
      }
    } catch (e) {
      // rollback
      setCurrent(prev);
      if (showQueue) {
        setQueueTracks((m) => (m[prev.id] ? { ...m, [prev.id]: { ...m[prev.id], liked: prev.liked } } : m));
      }
      setErr(e instanceof Error ? e.message : "操作失败");
    } finally {
      setLikePending(false);
    }
  }

  const title = useMemo(() => {
    if (!current) return "未播放";
    const a = current.artist ? `${current.artist} — ` : "";
    return `${a}${current.title}`;
  }, [current]);

  const artworkSeed = useMemo(() => {
    if (current?.tag) return `tag:${current.tag}`;
    if (current?.title) return `title:${current.title}`;
    return "none";
  }, [current?.tag, current?.title]);

  const subtitle = useMemo(() => {
    if (!current) return "";
    const parts: string[] = [];
    if (current.tag) parts.push(current.tag);
    if (current.album) parts.push(current.album);
    if (current.artist) parts.push(current.artist);
    return parts.join(" · ");
  }, [current]);

  const seekProgressPct = useMemo(() => {
    if (!duration || duration <= 0) return 0;
    return Math.min(100, Math.max(0, (curTime / duration) * 100));
  }, [curTime, duration]);

  const [progressHoverPct, setProgressHoverPct] = useState<number | null>(null);

  const updateProgressHover = useCallback((e: MouseEvent<HTMLDivElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const x = e.clientX - rect.left;
    if (rect.width <= 0) return;
    setProgressHoverPct(Math.min(100, Math.max(0, (x / rect.width) * 100)));
  }, []);

  const clearProgressHover = useCallback(() => {
    setProgressHoverPct(null);
  }, []);

  const hoverPreviewSeconds = useMemo(() => {
    if (progressHoverPct == null || !duration || duration <= 0) return null;
    return (progressHoverPct / 100) * duration;
  }, [progressHoverPct, duration]);

  /** 两端避免 translateX(-50%) 溢出裁切：左段左对齐、右段右对齐锚在指针位置 */
  const scrubTipStyle = useMemo((): CSSProperties => {
    if (progressHoverPct == null) return { left: "50%", transform: "translateX(-50%)" };
    const p = progressHoverPct;
    if (p <= 14) {
      return { left: `${p}%`, transform: "translateX(0)" };
    }
    if (p >= 86) {
      return { left: `${p}%`, transform: "translateX(-100%)" };
    }
    return { left: `${p}%`, transform: "translateX(-50%)" };
  }, [progressHoverPct]);

  const onSeekInput = useCallback((e: ChangeEvent<HTMLInputElement>) => {
    seekTo(Number(e.target.value));
  }, [seekTo]);

  return (
    <div className="home">
      <div className="home-main">
        <section className="panel player-panel">
          <div className={`player-card${showVolumePopover ? " volume-adjusting" : ""}`}>
            <div
              className={`player-progress-strip${isPlaying ? " playing" : ""}`}
              onMouseMove={updateProgressHover}
              onMouseEnter={updateProgressHover}
              onMouseLeave={clearProgressHover}
            >
              {progressHoverPct !== null && hoverPreviewSeconds !== null ? (
                <div className="player-progress-scrub-tip" style={scrubTipStyle} aria-hidden="true">
                  {fmt(hoverPreviewSeconds)} / {fmt(duration)}
                </div>
              ) : null}
              <div className="player-progress-track-wrap">
                <div className="player-progress-visual" aria-hidden="true">
                  <div className="player-progress-line-bg" />
                  <div className="player-progress-line-fill" style={{ width: `${seekProgressPct}%` }} />
                  <div className="player-progress-thumb" style={{ left: `${seekProgressPct}%` }} />
                </div>
                <input
                  type="range"
                  className="seek seek-topline-overlay"
                  min={0}
                  max={Math.max(1, duration || 1)}
                  step={0.25}
                  value={Math.min(curTime, duration || 0)}
                  onInput={onSeekInput}
                  onChange={onSeekInput}
                  aria-label="播放进度"
                />
              </div>
            </div>
            <div className="player-card-main">
              <div className="artwork" data-seed={artworkSeed} aria-hidden="true" />
              <div className="player-meta">
              <div className="player-meta-main">
              <div className="player-toprow">
                <div className="player-title">{title}</div>
              </div>
              <div className="player-subtitle">{subtitle || " "}</div>
              <div className="transport">
                <div className="transport-cluster">
                <button
                  type="button"
                  className="icon-btn"
                  onClick={toggleOrder}
                  title={order === "random" ? "随机播放" : "顺序播放"}
                  aria-label={order === "random" ? "随机播放" : "顺序播放"}
                >
                  {orderIcon === "repeat" ? (
                    <svg viewBox="0 0 24 24" aria-hidden="true">
                      <path
                        d="M17 1v3H7a4 4 0 0 0-4 4v1h2V8a2 2 0 0 1 2-2h10v3l4-4-4-4ZM7 23v-3h10a4 4 0 0 0 4-4v-1h-2v1a2 2 0 0 1-2 2H7v-3l-4 4 4 4Z"
                        fill="currentColor"
                      />
                    </svg>
                  ) : (
                    <svg viewBox="0 0 24 24" aria-hidden="true">
                      <path
                        d="M16 3h2.586L15 6.586 16.414 8 22 2.414V7h2V0h-7v2ZM2 7h2.5a4 4 0 0 1 3.2 1.6l2.6 3.4a6 6 0 0 0 4.8 2.4H22v-2h-4.9a4 4 0 0 1-3.2-1.6l-2.6-3.4A6 6 0 0 0 6.5 5H2v2Zm0 10h4.5a4 4 0 0 0 3.2-1.6l.7-.9-1.2-1.6-.7.9A2 2 0 0 1 6.5 15H2v2Zm20-1h-2.586L21 18.586 19.586 20 25.172 14.414V19h2v-7h-7v2h2.828L19.414 15.586 21 17.172Z"
                        fill="currentColor"
                      />
                    </svg>
                  )}
                </button>

                <button type="button" className="icon-btn" disabled={queue.length === 0} onClick={prevTrack} aria-label="上一首">
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M6 6h2v12H6V6Zm3 6 11-7v14L9 12Z" fill="currentColor" />
                  </svg>
                </button>

                <button
                  type="button"
                  className="play-btn"
                  disabled={!current}
                  onClick={() => void togglePlay()}
                  aria-label={isPlaying ? "暂停" : "播放"}
                  title={isPlaying ? "暂停" : "播放"}
                >
                  {isPlaying ? (
                    <svg viewBox="0 0 24 24" aria-hidden="true">
                      <path d="M7 6h3v12H7V6Zm7 0h3v12h-3V6Z" fill="currentColor" />
                    </svg>
                  ) : (
                    <svg viewBox="0 0 24 24" aria-hidden="true">
                      <path d="M8 5v14l11-7L8 5Z" fill="currentColor" />
                    </svg>
                  )}
                </button>

                <button type="button" className="icon-btn" disabled={queue.length === 0} onClick={nextTrack} aria-label="下一首">
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path d="M16 6h2v12h-2V6ZM4 5l11 7-11 7V5Z" fill="currentColor" />
                  </svg>
                </button>

                <button
                  type="button"
                  className="icon-btn"
                  onClick={() => setShowQueue((v) => !v)}
                  aria-label="播放列表"
                  title="播放列表"
                >
                  <svg viewBox="0 0 24 24" aria-hidden="true">
                    <path
                      d="M4 6h14v2H4V6Zm0 5h14v2H4v-2Zm0 5h10v2H4v-2Zm16-6V7h2v7.5a2.5 2.5 0 0 1-5 0V7h2v7.5a.5.5 0 0 0 1 0Z"
                      fill="currentColor"
                    />
                  </svg>
                </button>
                <div className="transport-volume-wrap" ref={volumeWrapRef}>
                  <button
                    type="button"
                    className={`icon-btn transport-volume-btn ${showVolumePopover ? "on" : ""}`}
                    aria-expanded={showVolumePopover}
                    aria-label="音量"
                    title="音量"
                    onClick={() => setShowVolumePopover((v) => !v)}
                  >
                    {volume === 0 ? (
                      <svg viewBox="0 0 24 24" aria-hidden="true">
                        <path
                          d="M16.5 12c0-1.77-1.02-3.29-2.5-4.03v2.21l2.45 2.45c.03-.2.05-.41.05-.63zm2.5 0c0 .94-.2 1.82-.54 2.64l1.51 1.51C20.63 14.91 21 13.5 21 12c0-4.28-2.99-7.86-7-8.77v2.06c2.89.86 5 3.54 5 6.71zM4.27 3L3 4.27 7.73 9H3v6h4l5 5v-6.73l4.25 4.25c-.67.52-1.42.93-2.25 1.18v2.06c1.38-.31 2.63-.95 3.69-1.81L19.73 21 21 19.73 9.27 8H9l-4-4zM12 4L9.91 6.09 12 8.18V4z"
                          fill="currentColor"
                        />
                      </svg>
                    ) : (
                      <svg viewBox="0 0 24 24" aria-hidden="true">
                        <path
                          d="M3 9v6h4l5 5V4L7 9H3zm13.5 3c0-1.77-1.02-3.29-2.5-4.03v8.05c1.48-.73 2.5-2.25 2.5-4.02zM14 3.23v2.06c2.89.86 5 3.54 5 6.71s-2.11 5.84-5 6.71v2.06c4.01-.91 7-4.49 7-8.77s-2.99-7.86-7-8.77z"
                          fill="currentColor"
                        />
                      </svg>
                    )}
                  </button>
                  {showVolumePopover ? (
                    <div className="volume-popover" role="dialog" aria-label="音量调节">
                      <div className="volume-range-vertical-wrap">
                        <input
                          type="range"
                          className="seek volume-range-vertical"
                          min={0}
                          max={1}
                          step={0.01}
                          value={volume}
                          onInput={(e) => onVolumeSlider(Number(e.currentTarget.value))}
                          onChange={(e) => onVolumeSlider(Number(e.currentTarget.value))}
                          aria-valuemin={0}
                          aria-valuemax={1}
                          aria-valuenow={volume}
                          aria-orientation="vertical"
                        />
                      </div>
                    </div>
                  ) : null}
                </div>
                </div>
              </div>
              </div>
              <div className="player-meta-rail">
                <button
                  type="button"
                  className={`heart-btn ${current?.liked ? "on" : ""} ${likePending ? "pending" : ""}`}
                  disabled={!current || likePending}
                  onClick={() => void toggleCurrentLike()}
                  title={current?.liked ? "取消喜欢" : "喜欢"}
                  aria-label={current?.liked ? "取消喜欢" : "喜欢"}
                >
                  {current?.liked ? "♥" : "♡"}
                </button>
              </div>
              </div>
            </div>
          </div>

          <div className="player-controls">
            <div className="inline">
              <span className="field-label">标签</span>
              <select
                value={tagFilter}
                onChange={(e) => {
                  setTagFilter(e.target.value);
                }}
              >
                <option value="">全部</option>
                {knownTags.map((t) => (
                  <option key={t} value={t}>
                    {t}
                  </option>
                ))}
              </select>
            </div>
            <div className="inline">
              <span className="field-label">范围</span>
              <select
                value={scope}
                onChange={(e) => {
                  const v = e.target.value;
                  if (v === "all" || v === "liked") setScope(v);
                }}
              >
                <option value="all">全部曲目</option>
                <option value="liked">我喜欢的</option>
              </select>
            </div>
            <p className="muted small player-hint">标签筛选同时作用于列表与歌单（每次启动扫描会重写标签）。</p>
          </div>

          {err ? <p className="error small" style={{ marginTop: "0.25rem" }}>{err}</p> : null}

          {/* 隐藏原生控件，仅用自定义控件控制 */}
          <audio ref={audioRef} className="audio audio-hidden" />
        </section>
      </div>

      {showQueue ? (
        <>
          <div className="queue-backdrop" role="button" tabIndex={0} onClick={() => setShowQueue(false)} />
          <aside className="queue-panel" role="dialog" aria-label="播放列表">
            <div className="queue-head">
              <div className="queue-title">播放列表</div>
              <button type="button" className="btn ghost" onClick={() => setShowQueue(false)}>
                关闭
              </button>
            </div>
            <ul className="queue-list">
              {queue.length === 0 ? (
                <li className="queue-empty muted">队列为空</li>
              ) : (
                queue.map((id, idx) => {
                  const t = queueTracks[id];
                  const label = t ? (t.artist ? `${t.title} — ${t.artist}` : t.title) : `曲目 #${id}`;
                  return (
                    <li key={id} className={idx === qi ? "active" : ""}>
                      <button
                        type="button"
                        className="queue-item"
                        onClick={() => {
                          setQi(idx);
                          setShowQueue(false);
                        }}
                      >
                        <span className="queue-idx">{idx + 1}</span>
                        <span className="queue-label" title={label}>
                          {label}
                        </span>
                      </button>
                    </li>
                  );
                })
              )}
            </ul>
          </aside>
        </>
      ) : null}
    </div>
  );
}
