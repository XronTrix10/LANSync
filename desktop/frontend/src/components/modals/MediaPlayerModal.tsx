import {
  AlertCircle,
  Download,
  ExternalLink,
  Loader2,
  Maximize,
  Minimize,
  Music,
  Pause,
  Play,
  RotateCcw,
  RotateCw,
  RefreshCw,
  Volume2,
  VolumeX,
  X,
} from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  BrowserOpenURL,
  WindowFullscreen,
  WindowIsFullscreen,
  WindowUnfullscreen,
} from "../../../wailsjs/runtime/runtime";
import type { FileInfo } from "../../types";
import { formatSize } from "../../types";

const SPEEDS = [0.5, 0.75, 1, 1.25, 1.5, 2];

function formatTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return "0:00";
  const total = Math.floor(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) {
    return `${h}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  }
  return `${m}:${String(s).padStart(2, "0")}`;
}

interface Props {
  file: FileInfo;
  streamUrl: string;
  mediaType: "video" | "audio";
  onClose: () => void;
  onDownload: (file: FileInfo) => void;
}

export function MediaPlayerModal({
  file,
  streamUrl,
  mediaType,
  onClose,
  onDownload,
}: Props) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const mediaRef = useRef<HTMLVideoElement | HTMLAudioElement | null>(null);

  const [isPlaying, setIsPlaying] = useState(false);
  const [isBuffering, setIsBuffering] = useState(true);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [volume, setVolume] = useState(1);
  const [isMuted, setIsMuted] = useState(false);
  const [playbackRate, setPlaybackRate] = useState(1);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [reloadKey, setReloadKey] = useState(0);
  const [showControls, setShowControls] = useState(true);
  const hideTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const hoveringControlsRef = useRef(false);

  const clearHideTimer = useCallback(() => {
    if (hideTimerRef.current) {
      clearTimeout(hideTimerRef.current);
      hideTimerRef.current = null;
    }
  }, []);

  const scheduleHideControls = useCallback(() => {
    clearHideTimer();
    if (mediaType !== "video" || !isPlaying || isBuffering || errorMsg || hoveringControlsRef.current) {
      return;
    }
    hideTimerRef.current = setTimeout(() => {
      setShowControls(false);
    }, 2500);
  }, [clearHideTimer, mediaType, isPlaying, isBuffering, errorMsg]);

  const revealControls = useCallback(() => {
    setShowControls(true);
    scheduleHideControls();
  }, [scheduleHideControls]);

  useEffect(() => {
    if (mediaType !== "video" || !isPlaying || isBuffering || errorMsg) {
      clearHideTimer();
      setShowControls(true);
    } else {
      scheduleHideControls();
    }
    return clearHideTimer;
  }, [mediaType, isPlaying, isBuffering, errorMsg, clearHideTimer, scheduleHideControls]);

  const togglePlay = useCallback(() => {
    const el = mediaRef.current;
    if (!el || errorMsg) return;
    if (el.paused) {
      el.play().catch(() => {
        setErrorMsg("Unable to start playback for this file.");
      });
    } else {
      el.pause();
    }
  }, [errorMsg]);

  const seekBy = useCallback((delta: number) => {
    const el = mediaRef.current;
    if (!el || !Number.isFinite(el.duration)) return;
    el.currentTime = Math.min(
      Math.max(0, el.currentTime + delta),
      el.duration,
    );
  }, []);

  const handleSeek = (value: number) => {
    const el = mediaRef.current;
    if (!el) return;
    el.currentTime = value;
    setCurrentTime(value);
  };

  const toggleMute = useCallback(() => {
    const el = mediaRef.current;
    if (!el) return;
    el.muted = !el.muted;
    setIsMuted(el.muted);
  }, []);

  const handleVolumeChange = (value: number) => {
    const el = mediaRef.current;
    if (!el) return;
    el.volume = value;
    el.muted = value === 0;
    setVolume(value);
    setIsMuted(value === 0);
  };

  const cycleSpeed = () => {
    const el = mediaRef.current;
    const idx = SPEEDS.indexOf(playbackRate);
    const next = SPEEDS[(idx + 1) % SPEEDS.length];
    setPlaybackRate(next);
    if (el) el.playbackRate = next;
  };

  const isFullscreenRef = useRef(false);
  const enteredFullscreenRef = useRef(false);

  const toggleFullscreen = useCallback(async () => {
    if (mediaType !== "video") return;
    const next = !isFullscreenRef.current;
    isFullscreenRef.current = next;
    setIsFullscreen(next);
    try {
      if (next) {
        const already = await WindowIsFullscreen();
        if (!already) {
          enteredFullscreenRef.current = true;
          WindowFullscreen();
        }
      } else if (enteredFullscreenRef.current) {
        enteredFullscreenRef.current = false;
        WindowUnfullscreen();
      }
    } catch {
      // Fall back to in-window fullscreen if runtime call fails.
    }
  }, [mediaType]);

  const handleRetry = () => {
    setErrorMsg(null);
    setIsBuffering(true);
    setReloadKey((k) => k + 1);
  };

  const handleOpenExternal = useCallback(() => {
    const el = mediaRef.current;
    if (el) {
      el.pause();
    }
    const goApp = (window as any)?.go?.main?.App;
    if (typeof goApp?.OpenInExternalPlayer === "function") {
      goApp.OpenInExternalPlayer(streamUrl).catch(() => {
        BrowserOpenURL(streamUrl);
      });
    } else {
      BrowserOpenURL(streamUrl);
    }
  }, [streamUrl]);

  const handleClose = useCallback(() => {
    if (enteredFullscreenRef.current) {
      enteredFullscreenRef.current = false;
      try {
        WindowUnfullscreen();
      } catch {
        // Ignore
      }
    }
    isFullscreenRef.current = false;
    setIsFullscreen(false);
    const el = mediaRef.current;
    if (el) {
      el.pause();
      el.removeAttribute("src");
      el.load();
    }
    onClose();
  }, [onClose]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.target instanceof HTMLInputElement && e.target.type !== "range") {
        return;
      }
      if (e.key === "Escape") {
        if (isFullscreenRef.current) {
          toggleFullscreen();
        } else {
          handleClose();
        }
      } else if (e.key === " ") {
        e.preventDefault();
        revealControls();
        togglePlay();
      } else if (e.key === "ArrowLeft") {
        e.preventDefault();
        revealControls();
        seekBy(-10);
      } else if (e.key === "ArrowRight") {
        e.preventDefault();
        revealControls();
        seekBy(10);
      } else if (e.key.toLowerCase() === "m") {
        revealControls();
        toggleMute();
      } else if (e.key.toLowerCase() === "f" && mediaType === "video") {
        revealControls();
        toggleFullscreen();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [handleClose, togglePlay, seekBy, toggleMute, toggleFullscreen, revealControls, mediaType]);

  // Cleanly abort stream & restore window state when unmounted.
  useEffect(() => {
    return () => {
      if (enteredFullscreenRef.current) {
        enteredFullscreenRef.current = false;
        try {
          WindowUnfullscreen();
        } catch {
          // Ignore
        }
      }
      const el = mediaRef.current;
      if (el) {
        el.pause();
        el.removeAttribute("src");
        el.load();
      }
    };
  }, []);

  const handleMediaError = () => {
    setIsBuffering(false);
    setIsPlaying(false);
    const code = mediaRef.current?.error?.code;
    if (code === MediaError.MEDIA_ERR_NETWORK) {
      setErrorMsg("Network error while streaming. The device may have disconnected.");
    } else if (code === MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED) {
      setErrorMsg(
        "This format or codec is not supported by your system WebView. You can download it instead.",
      );
    } else if (code === MediaError.MEDIA_ERR_DECODE) {
      setErrorMsg("Playback error: failed to decode this media file.");
    } else {
      setErrorMsg("Unable to stream this file.");
    }
  };

  return (
    <div
      className={`fixed inset-0 z-100 bg-black/80 backdrop-blur-md flex items-center justify-center ${
        isFullscreen ? "p-0" : "p-4"
      }`}
      onClick={handleClose}
    >
      <div
        ref={containerRef}
        onClick={(e) => e.stopPropagation()}
        onMouseMove={revealControls}
        onMouseEnter={revealControls}
        className={`relative flex flex-col bg-surface border border-border shadow-2xl overflow-hidden ${
          isFullscreen
            ? "fixed inset-0 w-screen h-screen rounded-none border-none"
            : mediaType === "video"
              ? "w-full max-w-4xl rounded-2xl"
              : "w-full max-w-lg rounded-2xl"
        } ${mediaType === "video" && !showControls ? "cursor-none" : ""}`}
      >
        {/* Top bar */}
        <div
          onMouseEnter={() => {
            hoveringControlsRef.current = true;
            clearHideTimer();
            setShowControls(true);
          }}
          onMouseLeave={() => {
            hoveringControlsRef.current = false;
            scheduleHideControls();
          }}
          className={`flex items-center justify-between gap-3 px-4 py-3 shrink-0 transition-opacity duration-300 ${
            mediaType === "video"
              ? `absolute top-0 left-0 right-0 z-20 bg-gradient-to-b from-black/80 via-black/45 to-transparent ${
                  showControls ? "opacity-100 pointer-events-auto" : "opacity-0 pointer-events-none"
                }`
              : "border-b border-border bg-bg-base/80"
          }`}
        >
          <div className="min-w-0">
            <p className="text-sm font-semibold text-text truncate" title={file.name}>
              {file.name}
            </p>
            <p className="text-[11px] font-mono text-dull">
              {mediaType === "video" ? "Video Stream" : "Audio Stream"} • {formatSize(file.size)}
            </p>
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            <button
              onClick={handleOpenExternal}
              title="Open in external player (VLC, IINA, Elmedia, QuickTime)"
              className="p-2 rounded-lg text-light hover:text-accent hover:bg-accent/10 transition-colors"
            >
              <ExternalLink size={16} />
            </button>
            <button
              onClick={() => onDownload(file)}
              title="Download file"
              className="p-2 rounded-lg text-light hover:text-accent hover:bg-accent/10 transition-colors"
            >
              <Download size={16} />
            </button>
            <button
              onClick={handleClose}
              title="Close player (Esc)"
              className="p-2 rounded-lg text-light hover:text-red hover:bg-red/10 transition-colors"
            >
              <X size={16} />
            </button>
          </div>
        </div>

        {/* Media stage */}
        <div
          className={`relative flex items-center justify-center bg-black ${
            isFullscreen ? "flex-1 min-h-0" : mediaType === "video" ? "aspect-video w-full" : "py-10 px-6 bg-bg-base/50"
          }`}
        >
          {mediaType === "video" ? (
            <video
              key={reloadKey}
              ref={mediaRef as React.RefObject<HTMLVideoElement>}
              src={streamUrl}
              autoPlay
              playsInline
              onClick={togglePlay}
              onDoubleClick={toggleFullscreen}
              onPlay={() => setIsPlaying(true)}
              onPause={() => setIsPlaying(false)}
              onWaiting={() => setIsBuffering(true)}
              onCanPlay={() => setIsBuffering(false)}
              onPlaying={() => setIsBuffering(false)}
              onLoadedMetadata={(e) => setDuration(e.currentTarget.duration || 0)}
              onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime || 0)}
              onError={handleMediaError}
              className="w-full h-full object-contain cursor-pointer"
            />
          ) : (
            <>
              <audio
                key={reloadKey}
                ref={mediaRef as React.RefObject<HTMLAudioElement>}
                src={streamUrl}
                autoPlay
                onPlay={() => setIsPlaying(true)}
                onPause={() => setIsPlaying(false)}
                onWaiting={() => setIsBuffering(true)}
                onCanPlay={() => setIsBuffering(false)}
                onPlaying={() => setIsBuffering(false)}
                onLoadedMetadata={(e) => setDuration(e.currentTarget.duration || 0)}
                onTimeUpdate={(e) => setCurrentTime(e.currentTarget.currentTime || 0)}
                onError={handleMediaError}
              />
              {!errorMsg && (
                <div className="flex flex-col items-center gap-4 text-center">
                  <div className="w-24 h-24 rounded-3xl bg-accent/15 border border-accent/30 flex items-center justify-center">
                    <Music size={40} className="text-accent" />
                  </div>
                  <p className="text-xs text-light">
                    {isBuffering ? "Buffering stream…" : isPlaying ? "Streaming audio" : "Paused"}
                  </p>
                </div>
              )}
            </>
          )}

          {/* Buffering overlay */}
          {isBuffering && !errorMsg && mediaType === "video" && (
            <div className="absolute inset-0 flex items-center justify-center pointer-events-none">
              <div className="p-3 rounded-full bg-black/60">
                <Loader2 size={28} className="animate-spin text-accent" />
              </div>
            </div>
          )}

          {/* Error overlay */}
          {errorMsg && (
            <div className="absolute inset-0 flex flex-col items-center justify-center gap-3 p-6 bg-bg-base/95 text-center">
              <AlertCircle size={32} className="text-red" />
              <p className="text-sm font-medium text-text max-w-md">{errorMsg}</p>
              <div className="flex items-center gap-2 mt-1">
                <button
                  onClick={handleOpenExternal}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold bg-accent text-bg-base hover:bg-accent/90 transition-colors"
                >
                  <ExternalLink size={13} /> Open in External Player
                </button>
                <button
                  onClick={handleRetry}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold bg-accent/15 text-accent border border-accent/30 hover:bg-accent/25 transition-colors"
                >
                  <RefreshCw size={13} /> Retry
                </button>
                <button
                  onClick={() => onDownload(file)}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold bg-panel text-text border border-border hover:border-accent/40 transition-colors"
                >
                  <Download size={13} /> Download Instead
                </button>
              </div>
            </div>
          )}
        </div>

        {/* Controls */}
        <div
          onMouseEnter={() => {
            hoveringControlsRef.current = true;
            clearHideTimer();
            setShowControls(true);
          }}
          onMouseLeave={() => {
            hoveringControlsRef.current = false;
            scheduleHideControls();
          }}
          className={`flex flex-col gap-2.5 px-4 py-3 shrink-0 transition-opacity duration-300 ${
            mediaType === "video"
              ? `absolute bottom-0 left-0 right-0 z-20 bg-gradient-to-t from-black/85 via-black/50 to-transparent ${
                  showControls ? "opacity-100 pointer-events-auto" : "opacity-0 pointer-events-none"
                }`
              : "bg-bg-base/90 border-t border-border"
          }`}
        >
          {/* Seek bar */}
          <div className="flex items-center gap-3">
            <span className="text-[11px] font-mono text-light w-12 text-right tabular-nums">
              {formatTime(currentTime)}
            </span>
            <input
              type="range"
              min={0}
              max={duration > 0 ? duration : 0}
              step={0.1}
              value={Math.min(currentTime, duration || 0)}
              onChange={(e) => handleSeek(parseFloat(e.target.value))}
              disabled={duration <= 0 || Boolean(errorMsg)}
              className="flex-1 h-1.5 accent-accent cursor-pointer disabled:opacity-40"
            />
            <span className="text-[11px] font-mono text-dull w-12 tabular-nums">
              {formatTime(duration)}
            </span>
          </div>

          {/* Action buttons */}
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5">
              <button
                onClick={() => seekBy(-10)}
                disabled={duration <= 0 || Boolean(errorMsg)}
                title="Back 10s (←)"
                className="p-2 rounded-lg text-light hover:text-text hover:bg-panel disabled:opacity-30 transition-colors"
              >
                <RotateCcw size={16} />
              </button>
              <button
                onClick={togglePlay}
                disabled={Boolean(errorMsg)}
                title={isPlaying ? "Pause (Space)" : "Play (Space)"}
                className="w-9 h-9 rounded-full bg-accent text-bg-base flex items-center justify-center hover:bg-accent/90 disabled:opacity-40 transition-colors"
              >
                {isBuffering && !isPlaying ? (
                  <Loader2 size={16} className="animate-spin" />
                ) : isPlaying ? (
                  <Pause size={16} />
                ) : (
                  <Play size={16} className="ml-0.5" />
                )}
              </button>
              <button
                onClick={() => seekBy(10)}
                disabled={duration <= 0 || Boolean(errorMsg)}
                title="Forward 10s (→)"
                className="p-2 rounded-lg text-light hover:text-text hover:bg-panel disabled:opacity-30 transition-colors"
              >
                <RotateCw size={16} />
              </button>
            </div>

            <div className="flex items-center gap-2">
              <button
                onClick={cycleSpeed}
                title="Playback speed"
                className="px-2 py-1 rounded-md text-[11px] font-mono font-semibold text-light bg-panel border border-border hover:text-accent hover:border-accent/40 transition-colors"
              >
                {playbackRate}x
              </button>

              <button
                onClick={toggleMute}
                title={isMuted ? "Unmute (M)" : "Mute (M)"}
                className="p-1.5 rounded-lg text-light hover:text-text hover:bg-panel transition-colors"
              >
                {isMuted || volume === 0 ? (
                  <VolumeX size={16} />
                ) : (
                  <Volume2 size={16} />
                )}
              </button>
              <input
                type="range"
                min={0}
                max={1}
                step={0.05}
                value={isMuted ? 0 : volume}
                onChange={(e) => handleVolumeChange(parseFloat(e.target.value))}
                className="w-20 h-1 accent-accent cursor-pointer"
              />

              {mediaType === "video" && (
                <button
                  onClick={toggleFullscreen}
                  title={isFullscreen ? "Exit fullscreen (F)" : "Fullscreen (F)"}
                  className="p-1.5 rounded-lg text-light hover:text-text hover:bg-panel transition-colors"
                >
                  {isFullscreen ? <Minimize size={16} /> : <Maximize size={16} />}
                </button>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
