import { useCallback } from 'react';
import { useNavigate } from 'react-router-dom';
import { useAuth } from '../../AuthContext';

/**
 * Leaves for the wall and signs out. The wall comes first so that signing
 * out doesn't bounce through the picker; /ambient shows whichever wall style
 * is set.
 */
export function useGoHome() {
  const navigate = useNavigate();
  const { signOut } = useAuth();
  return useCallback(() => {
    navigate('/ambient');
    void signOut();
  }, [navigate, signOut]);
}
