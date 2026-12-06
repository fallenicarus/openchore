import { useCallback } from 'react';
import { useNavigate } from 'react-router-dom';
import { useAuth } from '../../AuthContext';

/**
 * Leaves for the wall and signs out. The wall comes first so that signing
 * out doesn't bounce through the picker; /ambient shows whichever wall style
 * is set. With `signOut = false` (the sign-in picker, where nobody is
 * signed in) it only goes to the wall.
 */
export function useGoHome(signOutToo = true) {
  const navigate = useNavigate();
  const { signOut } = useAuth();
  return useCallback(() => {
    navigate('/ambient');
    if (signOutToo) void signOut();
  }, [navigate, signOut, signOutToo]);
}
