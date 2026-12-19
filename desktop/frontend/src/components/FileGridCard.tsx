import { Download, Play } from "lucide-react";
import { useState } from "react";
import type { FileInfo } from "../types";
import { formatSize, getFileExtension } from "../types";
import { FileIcon, fileIconColor } from "./FileIcon";
import { getMediaType } from "./FileRow";

const IMAGE_EXTS = new Set([
  "jpg",
  "jpeg",
  "png",
  "gif",
  "webp",
  "svg",
  "bmp",
  "ico",
  "heic",
  "tiff",
]);
const VIDEO_EXTS = new Set(["mp4", "mov", "m4v", "webm", "mkv", "avi"]);

interface Props {
  file: FileInfo;
  ip: string;
  token: string;
  onNavigate: (path: string) => void;
  onDownload: (file: FileInfo) => void;
  onPlay?: (file: FileInfo) => void;
  disabled: boolean;
}

export function FileGridCard({
  file,
  ip,
  token,
  onNavigate,
  onDownload,
  onPlay,
  disabled,
}: Props) {
  const [imgFailed, setImgFailed] = useState(false);
  const [videoFailed, setVideoFailed] = useState(false);

  const ext = getFileExtension(file.name);
  const isImage = !file.isDir && IMAGE_EXTS.has(ext);
  const isVideo = !file.isDir && VIDEO_EXTS.has(ext);
  const mediaType = !file.isDir ? getMediaType(file.name) : null;
  const iconColor = fileIconColor(file.name, file.isDir);

  const encodedPath = encodeURIComponent(file.path);
  const encodedToken = encodeURIComponent(token);
  const thumbUrl = `http://${ip}:34931/api/files/thumbnail?path=${encodedPath}&token=${encodedToken}`;
  const videoUrl = `http://${ip}:34931/api/files/download?path=${encodedPath}&token=${encodedToken}&stream=1#t=0.5`;

  return (
    <div
      onClick={() => {
        if (disabled) return;
        if (file.isDir) onNavigate(file.path);
        else if (mediaType && onPlay) onPlay(file);
      }}
      className={`group relative flex flex-col rounded-xl bg-surface/60 border border-border/60 hover:border-accent/40 hover:bg-surface transition-all duration-150 overflow-hidden ${
        file.isDir || (mediaType && onPlay) ? "cursor-pointer" : "cursor-default"
      }`}
    >
      {/* Thumbnail / Icon area */}
      <div className="relative aspect-square w-full bg-bg-base/60 flex items-center justify-center overflow-hidden">
        {token && isImage && !imgFailed ? (
          <img
            src={thumbUrl}
            alt={file.name}
            loading="lazy"
            onError={() => setImgFailed(true)}
            className="w-full h-full object-cover transition-transform duration-200 group-hover:scale-105"
          />
        ) : token && isVideo && !imgFailed ? (
          <>
            <img
              src={thumbUrl}
              alt={file.name}
              loading="lazy"
              onError={() => setImgFailed(true)}
              className="w-full h-full object-cover transition-transform duration-200 group-hover:scale-105"
            />
            <div className="absolute inset-0 flex items-center justify-center bg-black/25 pointer-events-none">
              <div className="w-8 h-8 rounded-full bg-black/60 flex items-center justify-center">
                <Play size={14} className="text-white fill-white ml-0.5" />
              </div>
            </div>
          </>
        ) : token && isVideo && !videoFailed ? (
          <>
            <video
              src={videoUrl}
              preload="metadata"
              muted
              playsInline
              onError={() => setVideoFailed(true)}
              className="w-full h-full object-cover pointer-events-none"
            />
            <div className="absolute inset-0 flex items-center justify-center bg-black/25 pointer-events-none">
              <div className="w-8 h-8 rounded-full bg-black/60 flex items-center justify-center">
                <Play size={14} className="text-white fill-white ml-0.5" />
              </div>
            </div>
          </>
        ) : (
          <FileIcon
            name={file.name}
            isDir={file.isDir}
            size={36}
            strokeWidth={1.3}
            style={{ color: iconColor }}
          />
        )}

        {/* Hover Get button */}
        <button
          onClick={(e) => {
            e.stopPropagation();
            onDownload(file);
          }}
          disabled={disabled}
          title={`Download ${file.name}`}
          className="absolute top-2 right-2 flex items-center gap-1 px-2 py-1 rounded-lg text-[10px] font-semibold bg-bg-base/85 text-text border border-border opacity-0 group-hover:opacity-100 hover:text-accent hover:border-accent/40 backdrop-blur-sm transition-all disabled:pointer-events-none"
        >
          <Download size={11} />
          Get
        </button>
      </div>

      {/* Metadata */}
      <div className="px-2.5 py-2 flex flex-col gap-0.5">
        <span
          className="text-xs font-medium text-text truncate"
          title={file.name}
        >
          {file.name}
        </span>
        <span className="text-[10px] font-mono text-dull">
          {file.isDir ? "Folder" : formatSize(file.size)}
        </span>
      </div>
    </div>
  );
}
