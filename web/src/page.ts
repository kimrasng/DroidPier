export type Account = {
  Username: string
  DisplayName: string
  Email: string
  Admin: boolean
  Disabled: boolean
  HasKey: boolean
}

export type Device = {
  Name: string
  Kind: "avd" | "phone"
  IP: string
  Owner: string
  API: number
  Image: string
  Port: number
  Status: string
  Detail: string
  Commands: string[] | null
  CanAssign: boolean
  CanControl: boolean
  KeyMismatch: boolean
  CanRekey: boolean
}

export type Install = {
  Username: string
  Command: string
  PowerShell: string
  Expires: string
}

export type Laptop = {
  ID: string
  Owner: string
  Name: string
  Created: string
  LastSeen: string
}

export type Invite = {
  ID: string
  Name: string
  Email: string
  Admin: boolean
  Status: "pending" | "used" | "expired" | "revoked"
  Created: string
  Expires: string
  UsedBy: string
  CreatedBy: string
}

export type Link = {
  Kind: "invite" | "reset"
  Username: string
  Name: string
  Email: string
  URL: string
  Expires: string
  Admin: boolean
  Mailed: boolean
  MailError: string
}

export type TokenPage = {
  Kind: "invite" | "reset"
  CSRF: string
  Error: string
  Expires: string
  Invalid: boolean
  Admin: boolean
  Username: string
  DisplayName: string
  Email: string
  Inviter: string
  Help: string
}

export type DashboardPage = {
  Viewer: Account
  CSRF: string
  Notice: string
  Error: string
  HostError: string
  Users: Account[] | null
  Devices: Device[] | null
  JobBusy: boolean
  Install: Install | null
  InstallHelp: string
  Laptops: Laptop[] | null
  Forwarding: boolean
  Link: Link | null
  Invites: Invite[] | null
  Mail: boolean
  MailHelp: string
}
