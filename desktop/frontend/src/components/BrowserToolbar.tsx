import {
  ArrowDownAZ,
  ChevronUp,
  ClipboardPaste,
  Clock,
  FolderPlus,
  FolderUp,
  LayoutGrid,
  List,
  Loader2,
  Plus,
  RefreshCw,
  Search,
  Upload,
  X,
} from "lucide-react";
import { useEffect, useState } from "react";

interface Props {
  currentPath: string;
  parentPath: string;
  deviceRootPath: string;
  loading: boolean;
  uploading: boolean;
  disabled: boolean;
  onNavigate: (path: string) => void;
  onUploadFiles: () => void;
  onUploadFolder: () => void;
  onCreateFolderClick: () => void;
  onShareClipboard: () => void;
  searchQuery: string;
  setSearchQuery: (query: string) => void;
  isSearchActive: boolean;
  setIsSearchActive: (active: boolean) => void;
  sortBy: "name" | "recent";
  onToggleSort: () => void;
  viewMode: "list" | "grid";
  onToggleViewMode: () => void;
}

export function BrowserToolbar({
  currentPath,
  parentPath,
  deviceRootPath,
  loading,
  uploading,
  disabled,
  onNavigate,
  onUploadFiles,
  onUploadFolder,
  onCreateFolderClick,
  onShareClipboard,
  searchQuery,
  setSearchQuery,
  isSearchActive,
  setIsSearchActive,
  sortBy,
  onToggleSort,
  viewMode,
  onToggleViewMode,
}: Props) {
  const [showAddMenu, setShowAddMenu] = useState(false);

  useEffect(() => {
    const handleClickOutside = () => setShowAddMenu(false);
    if (showAddMenu) document.addEventListener("click", handleClickOutside);
    return () => document.removeEventListener("click", handleClickOutside);
  }, [showAddMenu]);
  // ── Path Calculations ──
  const cleanPath = (p: string) =>
    p ? p.replace(/\\/g, "/").replace(/\/+/g, "/") : "";

  let normPath = cleanPath(currentPath);
  let normRoot = cleanPath(deviceRootPath);

  if (normRoot.length > 1 && normRoot.endsWith("/"))
    normRoot = normRoot.slice(0, -1);
  if (normPath.length > 1 && normPath.endsWith("/"))
    normPath = normPath.slice(0, -1);

  let displayPath = normPath;
  if (normRoot && normPath.startsWith(normRoot)) {
    displayPath = normPath.substring(normRoot.length);
  }
  if (!displayPath.startsWith("/")) displayPath = "/" + displayPath;
  displayPath = cleanPath(displayPath);

  const pathSegments = displayPath
    .split("/")
    .filter((seg) => seg.trim().length > 0 && seg !== ".");

  const isRoot = pathSegments.length === 0;
  const canGoUp = !isRoot && parentPath;

  const MAX_SEGMENTS = 5;
  const showEllipsis = pathSegments.length > MAX_SEGMENTS;
  const visibleSegments = showEllipsis
    ? pathSegments.slice(-MAX_SEGMENTS)
    : pathSegments;

  const buildAbsolutePath = (relativePath: string) => {
    if (!normRoot) return relativePath;
    return normRoot === "/" ? relativePath : normRoot + relativePath;
  };

  return (
    <div className="flex items-center gap-2 px-2 py-2.5 border-b border-border bg-surface/60 shrink-0 h-12">
      <button
        onClick={() => onNavigate(parentPath || "/")}
        disabled={!canGoUp || disabled}
        title="Goto parent folder"
        className="p-1.5 rounded-lg text-dull border border-transparent hover:text-text hover:bg-panel hover:border-border disabled:opacity-25 disabled:cursor-not-allowed transition-all"
      >
        <ChevronUp size={16} />
      </button>

      {/* ── DYNAMIC AREA: Search Input OR Breadcrumbs ── */}
      {isSearchActive ? (
        <div className="flex-1 flex items-center gap-2 px-2 bg-bg-base/50 border border-accent/30 rounded-lg h-full">
          <Search size={14} className="text-accent shrink-0" />
          <input
            autoFocus
            type="text"
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder="Search locally..."
            className="flex-1 bg-transparent border-none outline-none text-text placeholder-dull min-w-0"
          />
          <button
            onClick={() => {
              setSearchQuery("");
              setIsSearchActive(false);
            }}
            className="p-1 text-light hover:text-text rounded"
          >
            <X size={14} />
          </button>
        </div>
      ) : (
        <div className="flex-1 flex items-center gap-1 overflow-x-auto hide-scrollbar min-w-0">
          <button
            onClick={() => onNavigate("/")}
            className="text-[11px] font-mono text-dull hover:text-accent transition-colors shrink-0 px-1 py-0.5 rounded hover:bg-accent/8"
          >
            /
          </button>

          {showEllipsis && (
            <span className="flex items-center gap-1 shrink-0">
              <span className="text-[11px] font-mono px-1 py-0.5 text-light select-none">
                ...
              </span>
            </span>
          )}

          {visibleSegments.map((seg, i) => {
            const originalIndex =
              pathSegments.length - visibleSegments.length + i;
            const relativeSegPath =
              "/" + pathSegments.slice(0, originalIndex + 1).join("/");
            const absoluteSegPath = buildAbsolutePath(relativeSegPath);
            const isLast = originalIndex === pathSegments.length - 1;

            const showSeparator = showEllipsis || i > 0;

            return (
              <span
                key={originalIndex}
                className="flex items-center gap-1 shrink-0 min-w-0"
              >
                {showSeparator && (
                  <span className="text-border text-[11px]">/</span>
                )}

                <button
                  onClick={() => !isLast && onNavigate(absoluteSegPath)}
                  title={seg}
                  className={`
                    text-[11px] font-mono px-1 py-0.5 rounded transition-colors truncate max-w-30
                    ${isLast ? "text-text cursor-default" : "text-dull hover:text-accent hover:bg-accent/8 cursor-pointer"}
                  `}
                >
                  {seg}
                </button>
              </span>
            );
          })}
        </div>
      )}

      {/* ── Actions ── */}
      <div className="flex items-center gap-1.5 shrink-0">
        <button
          onClick={onToggleViewMode}
          disabled={disabled}
          title={viewMode === "list" ? "Switch to Grid view" : "Switch to List view"}
          className={`p-1.5 rounded-lg border transition-all disabled:opacity-30 ${viewMode === "grid"
            ? "text-accent bg-accent/10 border-accent/30 hover:bg-accent/15"
            : "text-dull border-transparent hover:text-text hover:bg-panel hover:border-border"
            }`}
        >
          {viewMode === "list" ? <LayoutGrid size={14} /> : <List size={14} />}
        </button>
        <button
          onClick={onToggleSort}
          disabled={disabled}
          title={
            sortBy === "recent"
              ? "Sorted by Recent (click for A-Z)"
              : "Sorted A-Z (click for Recent)"
          }
          className={`flex items-center gap-1 px-2 py-1.5 rounded-lg text-[11px] font-medium border transition-all disabled:opacity-30 ${sortBy === "recent"
            ? "text-accent bg-accent/10 border-accent/30 hover:bg-accent/15"
            : "text-dull border-transparent hover:text-text hover:bg-panel hover:border-border"
            }`}
        >
          {sortBy === "recent" ? (
            <Clock size={13} />
          ) : (
            <ArrowDownAZ size={14} />
          )}
        </button>
        <button
          onClick={() => onNavigate(currentPath)}
          disabled={disabled}
          title="Refresh"
          className="p-1.5 rounded-lg text-dull border border-transparent hover:text-text hover:bg-panel hover:border-border disabled:opacity-30 transition-all"
        >
          <RefreshCw size={14} className={loading ? "animate-spin" : ""} />
        </button>
        <div className="w-px h-4 bg-border" />

        {!isSearchActive && (
          <button
            onClick={() => setIsSearchActive(true)}
            disabled={disabled}
            title="Search for files"
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg font-semibold text-gold bg-gold/8 border border-gold/25 hover:bg-gold/15 hover:border-gold/40 disabled:opacity-40 transition-all"
          >
            <Search size={12} /> Search
          </button>
        )}

        <div className="relative" onClick={(e) => e.stopPropagation()}>
          <button
            onClick={() => setShowAddMenu((prev) => !prev)}
            disabled={disabled}
            title="Add files or folder"
            className={`p-2 rounded-lg border transition-all disabled:opacity-40 ${showAddMenu
              ? "bg-panel text-accent border-accent/40"
              : "bg-accent text-bg-base border-transparent hover:bg-accent/80"
              }`}
          >
            {uploading ? (
              <Loader2 size={15} className="animate-spin" />
            ) : (
              <Plus
                size={15}
                className={`transition-transform duration-200 ${showAddMenu ? "rotate-45" : ""}`}
              />
            )}
          </button>

          {showAddMenu && (
            <div className="absolute right-0 top-full mt-2 z-50 w-44 rounded-xl bg-panel border border-border shadow-[0_8px_30px_rgb(0,0,0,0.5)] p-1.5 flex flex-col gap-1">
              <button
                onClick={() => {
                  setShowAddMenu(false);
                  onUploadFiles();
                }}
                className="w-full rounded-lg flex items-center gap-2.5 px-3 py-2 text-xs font-medium text-purple hover:bg-purple/15 transition-colors"
              >
                <Upload size={14} /> Upload Files
              </button>
              <button
                onClick={() => {
                  setShowAddMenu(false);
                  onUploadFolder();
                }}
                className="w-full rounded-lg flex items-center gap-2.5 px-3 py-2 text-xs font-medium text-gold hover:bg-gold/15 transition-colors"
              >
                <FolderUp size={14} /> Upload Folder
              </button>
              <button
                onClick={() => {
                  setShowAddMenu(false);
                  onCreateFolderClick();
                }}
                className="w-full rounded-lg flex items-center gap-2.5 px-3 py-2 text-xs font-medium text-accent hover:bg-accent/15 transition-colors"
              >
                <FolderPlus size={14} /> Create Folder
              </button>
            </div>
          )}
        </div>

        <button
          onClick={onShareClipboard}
          disabled={disabled}
          title="Share Clipboard"
          className="p-2 rounded-lg text-black bg-purple border border-purple/25 hover:bg-purple/80 disabled:opacity-40 transition-all"
        >
          <ClipboardPaste size={15} />
        </button>
      </div>
    </div>
  );
}
