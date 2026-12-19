import { Download, Play } from "lucide-react";
import type { FileInfo } from "../types";
import { formatSize, getFileExtension } from "../types";
import { FileIcon, fileIconColor } from "./FileIcon";

const STREAM_VIDEO_EXTS = new Set(["mp4", "m4v", "mov", "webm", "mkv", "avi", "3gp"]);
const STREAM_AUDIO_EXTS = new Set(["mp3", "wav", "flac", "aac", "ogg", "opus", "m4a", "wma"]);

export function getMediaType(name: string): "video" | "audio" | null {
  const ext = getFileExtension(name);
  if (STREAM_VIDEO_EXTS.has(ext)) return "video";
  if (STREAM_AUDIO_EXTS.has(ext)) return "audio";
  return null;
}

interface FileRowProps {
  file: FileInfo;
  onNavigate: (path: string) => void;
  onDownload: (file: FileInfo) => void;
  onPlay?: (file: FileInfo) => void;
  disabled: boolean;
}

export function FileRow({
  file,
  onNavigate,
  onDownload,
  onPlay,
  disabled,
}: FileRowProps) {
  const iconColor = fileIconColor(file.name, file.isDir);
  const mediaType = !file.isDir ? getMediaType(file.name) : null;

  return (
    <div
      className="group grid grid-cols-[1fr_80px_112px] items-center px-5 py-2.5 min-h-11 border-b border-border/50 hover:bg-surface/80 transition-colors duration-100 cursor-default"
      onClick={() => {
        if (disabled) return;
        if (file.isDir) onNavigate(file.path);
        else if (mediaType && onPlay) onPlay(file);
      }}
      style={{ cursor: file.isDir || (mediaType && onPlay) ? "pointer" : "default" }}
    >
      <div className="flex items-center gap-3 min-w-0 pr-4">
        <FileIcon
          name={file.name}
          isDir={file.isDir}
          size={15}
          strokeWidth={1.5}
          style={{ color: iconColor, flexShrink: 0 }}
        />
        <span
          className={`text-sm truncate transition-colors ${
            file.isDir
              ? "text-text font-medium group-hover:text-light"
              : "text-light group-hover:text-text"
          }`}
        >
          {file.name}
        </span>
      </div>
      <span className="text-[11px] font-mono text-dull">
        {file.isDir ? "—" : formatSize(file.size)}
      </span>
      <div className="flex justify-end gap-1">
        {mediaType && onPlay && (
          <button
            onClick={(e) => {
              e.stopPropagation();
              onPlay(file);
            }}
            disabled={disabled}
            title={`Stream ${file.name}`}
            className="flex items-center gap-1 px-2 py-1 rounded-lg text-[11px] font-semibold text-accent border border-transparent opacity-0 group-hover:opacity-100 hover:bg-accent/10 hover:border-accent/25 disabled:pointer-events-none transition-all duration-150"
          >
            <Play size={11} />
            Play
          </button>
        )}
        <button
          onClick={(e) => {
            e.stopPropagation();
            onDownload(file);
          }}
          disabled={disabled}
          className="flex items-center gap-1.5 px-2.5 py-1 rounded-lg text-[11px] font-semibold text-dull border border-transparent opacity-0 group-hover:opacity-100 hover:text-accent hover:bg-accent/8 hover:border-accent/25 disabled:pointer-events-none transition-all duration-150"
        >
          <Download size={11} />
          Get
        </button>
      </div>
    </div>
  );
}
