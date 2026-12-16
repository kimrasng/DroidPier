export type Account = {
  Username: string
  DisplayName: string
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
  Port: number
  Status: string
  Detail: string
  Commands: string[] | null
  CanAssign: boolean
  CanControl: boolean
}

export type Install = {
  Username: string
  Command: string
  Expires: string
}

export type Laptop = {
  ID: string
  Owner: string
  Name: string
  Created: string
  LastSeen: string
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
}
