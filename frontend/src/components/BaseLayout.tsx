import { Link, NavLink, Outlet } from 'react-router-dom';
import {
  AppBar,
  Box,
  Button,
  Container,
  IconButton,
  Menu,
  MenuItem,
  Toolbar,
  Tooltip,
  Typography,
} from '@mui/material';
import Footer from './Footer.tsx';
import { useAuth } from '../hooks/useAuth.ts';
import { useInstanceName } from '../hooks/useInstanceName.ts';
import { useCurrentPermissions } from '../hooks/useCurrentPermissions.ts';
import './BaseLayout.scss';
import MenuIcon from '@mui/icons-material/Menu';
import { useState, type MouseEvent } from 'react';
import { ROUTES } from '../routes.ts';

export default function BaseLayout() {
  const { username, logout } = useAuth();
  const { isAdmin } = useCurrentPermissions();
  const instanceName = useInstanceName();
  const [anchorElNav, setAnchorElNav] = useState<null | HTMLElement>(null);
  const [anchorElUser, setAnchorElUser] = useState<null | HTMLElement>(null);

  const tabs: { to: string; label: string }[] = [
    { to: ROUTES.maps, label: 'Maps' },
    ...(isAdmin
      ? [
          { to: ROUTES.users, label: 'Users' },
          { to: ROUTES.groups, label: 'Groups' },
          { to: ROUTES.sync, label: 'Sync' },
          { to: ROUTES.audit, label: 'Audit log' },
        ]
      : []),
  ];

  const handleOpenNavMenu = (event: MouseEvent<HTMLElement>) => {
    setAnchorElNav(event.currentTarget);
  };
  const handleOpenUserMenu = (event: MouseEvent<HTMLElement>) => {
    setAnchorElUser(event.currentTarget);
  };

  const handleCloseNavMenu = () => {
    setAnchorElNav(null);
  };

  const handleCloseUserMenu = () => {
    setAnchorElUser(null);
  };

  const handleLogout = () => {
    handleCloseUserMenu();
    logout();
  };

  return (
    <Box className="base-layout">
      <AppBar position="static" className="base-layout__app-bar">
        <Container maxWidth="xl">
          <Toolbar disableGutters>
            <Box className="base-layout__nav-toggle">
              <IconButton
                size="large"
                aria-label="Open navigation menu"
                aria-controls="nav-menu"
                aria-haspopup="true"
                onClick={handleOpenNavMenu}
                color="inherit"
              >
                <MenuIcon />
              </IconButton>
              <Menu
                id="nav-menu"
                anchorEl={anchorElNav}
                anchorOrigin={{
                  vertical: 'bottom',
                  horizontal: 'left',
                }}
                transformOrigin={{
                  vertical: 'top',
                  horizontal: 'left',
                }}
                open={Boolean(anchorElNav)}
                onClose={handleCloseNavMenu}
              >
                {tabs.map((tab) => (
                  <MenuItem
                    key={tab.to}
                    component={NavLink}
                    to={tab.to}
                    onClick={handleCloseNavMenu}
                  >
                    {tab.label}
                  </MenuItem>
                ))}
              </Menu>
            </Box>

            <Typography
              variant="h6"
              noWrap
              component={Link}
              to={ROUTES.root}
              className="base-layout__brand"
            >
              {instanceName || 'TileServe'}
            </Typography>

            <Box className="base-layout__nav">
              {tabs.map((tab) => (
                <Button
                  key={tab.to}
                  component={NavLink}
                  to={tab.to}
                  className="base-layout__nav-link"
                >
                  {tab.label}
                </Button>
              ))}
            </Box>
            <Box>
              <Tooltip title="Account">
                <Button
                  onClick={handleOpenUserMenu}
                  aria-controls="user-menu"
                  aria-haspopup="true"
                  className="base-layout__user-button"
                >
                  {username}
                </Button>
              </Tooltip>
              <Menu
                id="user-menu"
                anchorEl={anchorElUser}
                anchorOrigin={{
                  vertical: 'bottom',
                  horizontal: 'right',
                }}
                transformOrigin={{
                  vertical: 'top',
                  horizontal: 'right',
                }}
                open={Boolean(anchorElUser)}
                onClose={handleCloseUserMenu}
              >
                <MenuItem onClick={handleLogout}>Logout</MenuItem>
              </Menu>
            </Box>
          </Toolbar>
        </Container>
      </AppBar>

      <Container maxWidth={false} className="base-layout__content">
        <Outlet />
      </Container>
      <Footer />
    </Box>
  );
}
