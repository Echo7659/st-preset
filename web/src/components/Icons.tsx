import type { SVGProps } from 'react';

type Props = SVGProps<SVGSVGElement>;

function Icon({ children, ...props }: Props & { children: React.ReactNode }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" {...props}>
      {children}
    </svg>
  );
}

export const SlidersIcon = (props: Props) => <Icon {...props}><path d="M4 7h10M18 7h2M4 17h2M10 17h10M14 4v6M6 14v6" /></Icon>;
export const ServerIcon = (props: Props) => <Icon {...props}><rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/><path d="M7 7h.01M7 17h.01"/></Icon>;
export const PulseIcon = (props: Props) => <Icon {...props}><path d="M3 12h4l2-6 4 12 2-6h6"/></Icon>;
export const UploadIcon = (props: Props) => <Icon {...props}><path d="M12 16V4M7 9l5-5 5 5M4 20h16"/></Icon>;
export const ChevronIcon = (props: Props) => <Icon {...props}><path d="m9 18 6-6-6-6"/></Icon>;
export const CheckIcon = (props: Props) => <Icon {...props}><path d="m5 12 4 4L19 6"/></Icon>;
export const SearchIcon = (props: Props) => <Icon {...props}><circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/></Icon>;
export const TrashIcon = (props: Props) => <Icon {...props}><path d="M4 7h16M9 7V4h6v3M7 7l1 13h8l1-13"/></Icon>;
export const PlusIcon = (props: Props) => <Icon {...props}><path d="M12 5v14M5 12h14"/></Icon>;
export const DownloadIcon = (props: Props) => <Icon {...props}><path d="M12 4v12M7 11l5 5 5-5M4 20h16"/></Icon>;
export const RefreshIcon = (props: Props) => <Icon {...props}><path d="M20 7v5h-5M4 17v-5h5M6.2 8a7 7 0 0 1 11.5-2L20 8M4 16l2.3 2a7 7 0 0 0 11.5-2"/></Icon>;
export const KeyIcon = (props: Props) => <Icon {...props}><circle cx="8" cy="15" r="4"/><path d="m11 12 8-8M15 8l3 3M17 6l2 2"/></Icon>;
export const CopyIcon = (props: Props) => <Icon {...props}><rect x="8" y="8" width="11" height="11" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/></Icon>;
export const LogoutIcon = (props: Props) => <Icon {...props}><path d="M10 17l5-5-5-5M15 12H3M15 4h4a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-4"/></Icon>;
