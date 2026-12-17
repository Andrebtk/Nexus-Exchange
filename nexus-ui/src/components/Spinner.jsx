import { theme } from '../theme';

// Small loading spinner. The `spin` animation is defined in index.css.
export function Spinner({ size = 20, color = theme.accent }) {
  return (
    <div style={{
      width: `${size}px`,
      height: `${size}px`,
      border: `2px solid ${theme.border}`,
      borderTop: `2px solid ${color}`,
      borderRadius: '50%',
      animation: 'spin 1s linear infinite',
      display: 'inline-block',
      verticalAlign: 'middle'
    }} />
  );
}
