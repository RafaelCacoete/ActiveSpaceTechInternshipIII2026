import { Button as BaseButton } from '@base-ui/react';
import { Link, useLocation } from 'react-router-dom';

import { inMode } from '@/utils/mode';

import styles from './Button.module.scss';

type ButtonProps = {
  variant?: 'default' | 'outline' | 'ghost' | 'destructive' | 'link';
  size?: 'sizeDefault' | 'xs' | 'icon' | 'iconLg';
  // variant link only: a route of the app ('/launch'), which stays in the
  // tab's mode -- a link in a replay tab goes to the replay's /launch.
  to?: string;
  // variant link only: open `to` in a new tab, outside this tab's mode (the
  // simulator is a tab of its own).
  newTab?: boolean;
  children: React.ReactNode;
} & BaseButton.Props;

export default function Button({
  variant = 'default',
  size = 'sizeDefault',
  to,
  newTab = false,
  children,
  className,
  ...props
}: ButtonProps) {
  const location = useLocation();
  const href = to === undefined ? undefined : newTab ? to : inMode(to);

  return (
    <BaseButton
      className={`${styles.button} ${className} ${styles[variant]} ${variant === 'link' && location.pathname === href ? styles.active : ''} ${styles[size]}`}
      {...props}
      // A client-side link, not a page load: the socket, and with it a
      // replay's place or a simulator's rocket, lives as long as the tab.
      render={
        variant === 'link' && href !== undefined ? (
          newTab ? (
            <a href={href} target="_blank" rel="noopener">
              {children}
            </a>
          ) : (
            <Link to={href}>{children}</Link>
          )
        ) : undefined
      }
      nativeButton={variant !== 'link'}
      role={variant === 'link' ? 'link' : undefined}
    >
      {variant !== 'link' && children}
    </BaseButton>
  );
}
