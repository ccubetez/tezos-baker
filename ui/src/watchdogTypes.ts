export type WatchdogState = {
  Enabled: boolean;
  Recovery: boolean;
  Armed: boolean;
  CanArm: boolean;
  Status: string;
  Reason: string;
  Attempts: number;
  Next: number;
  Since: number;
  Vote: string;
  History: { At: number; Code: string }[] | null;
};

export type TelegramState = {
  Available: boolean;
  Enabled: boolean;
  Saved: boolean;
  Busy: boolean;
  Error: string;
  Status: string;
  LastSent: number;
};
