interface LogoMarkProps {
  className?: string;
}

// Payslip-line mark: three rules of different length on a solid square.
export function LogoMark({ className = "size-9" }: LogoMarkProps) {
  return (
    <svg viewBox="0 0 36 36" className={className} aria-hidden="true">
      <rect width="36" height="36" rx="8" fill="currentColor" />
      <rect x="9" y="10" width="18" height="3.5" rx="1.75" fill="#fff" />
      <rect x="9" y="16.25" width="12" height="3.5" rx="1.75" fill="#fff" fillOpacity="0.75" />
      <rect x="9" y="22.5" width="15" height="3.5" rx="1.75" fill="#fff" fillOpacity="0.5" />
    </svg>
  );
}
