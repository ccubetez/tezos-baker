export type UpdateState = {
  Current: string;
  Latest: string;
  Preview: boolean;
  Size: number;
  Target: string;
  Installed: string;
  Octez:
    | "current"
    | "available"
    | "external"
    | "missing"
    | "invalid"
    | "newer"
    | "blocked";
  Daily: boolean;
  Download: boolean;
  Previews: boolean;
  Automatic: boolean;
  Checked: number;
  Task: "" | "check" | "download" | "apply" | "octez";
  Done: number;
  Total: number;
  Ready: boolean;
  Restart: boolean;
  Manual: boolean;
  Updated: boolean;
  Block: "" | "running" | "wallet" | "busy" | "restart" | "watch";
  Error:
    | ""
    | "network"
    | "integrity"
    | "disk"
    | "install"
    | "config"
    | "cancelled"
    | "manual"
    | "octez"
    | "stale"
    | "busy";
  Nonce: string;
};
