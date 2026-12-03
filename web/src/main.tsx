import React from 'react'
import { createRoot } from 'react-dom/client'
import { SpatialBoot, type WebSpatialBootError } from '@webspatial/react-sdk'
import { ComputerPanel } from './ComputerPanel'
import './styles/computer.css'

const rootEl = document.getElementById('root')
if (!rootEl) {
  throw new Error('#root element not found')
}

createRoot(rootEl).render(
  <React.StrictMode>
    <SpatialBoot
      onError={(err: WebSpatialBootError) => {
        console.error('[netsight-mr] SpatialBoot error:', err)
      }}
    >
      <ComputerPanel />
    </SpatialBoot>
  </React.StrictMode>,
)
