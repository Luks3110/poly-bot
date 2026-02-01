// Package execution provides transaction signing and execution capabilities
// for the arbitrage engine. This package handles secure key management and
// EVM transaction signing for Polygon (Polymarket).
package execution

import (
	"crypto/ecdsa"
	"errors"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// ErrInvalidPrivateKey is returned when the private key is malformed.
var ErrInvalidPrivateKey = errors.New("invalid private key format")

// ErrNilTransaction is returned when attempting to sign a nil transaction.
var ErrNilTransaction = errors.New("transaction cannot be nil")

// ErrNilChainID is returned when chain ID is nil.
var ErrNilChainID = errors.New("chain ID cannot be nil")

// Signer handles EVM transaction signing for Polygon.
// The private key is stored internally and NEVER exposed through any method.
// All signing operations use EIP-155 replay protection.
type Signer struct {
	// privateKey is stored internally and never exposed.
	// This field MUST NOT be logged, serialized, or returned by any method.
	privateKey *ecdsa.PrivateKey

	// address is the public address derived from the private key.
	// This can be safely exposed for verification purposes.
	address common.Address
}

// NewSigner creates a new Signer from a hex-encoded private key.
// The private key can optionally have a "0x" prefix.
//
// Security: The private key is validated and stored internally.
// It is NEVER logged, included in error messages, or exposed through any method.
//
// Parameters:
//   - privateKeyHex: Hex-encoded ECDSA private key (with or without 0x prefix)
//
// Returns:
//   - *Signer: A configured signer ready to sign transactions
//   - error: ErrInvalidPrivateKey if the key format is invalid
func NewSigner(privateKeyHex string) (*Signer, error) {
	// Validate input is not empty
	if privateKeyHex == "" {
		return nil, ErrInvalidPrivateKey
	}

	// Strip 0x prefix if present
	cleanKey := strings.TrimPrefix(privateKeyHex, "0x")
	cleanKey = strings.TrimPrefix(cleanKey, "0X")

	// Validate hex length (32 bytes = 64 hex characters)
	if len(cleanKey) != 64 {
		return nil, ErrInvalidPrivateKey
	}

	// Parse the private key
	privateKey, err := crypto.HexToECDSA(cleanKey)
	if err != nil {
		// SECURITY: Do not include the original error which might contain key data
		return nil, ErrInvalidPrivateKey
	}

	// Derive public address from private key
	publicKey := privateKey.Public()
	publicKeyECDSA, ok := publicKey.(*ecdsa.PublicKey)
	if !ok {
		return nil, ErrInvalidPrivateKey
	}

	address := crypto.PubkeyToAddress(*publicKeyECDSA)

	return &Signer{
		privateKey: privateKey,
		address:    address,
	}, nil
}

// Sign signs an EVM transaction using EIP-155 replay protection.
// The signed transaction can be broadcast to the Polygon network.
//
// Parameters:
//   - tx: The unsigned transaction to sign
//   - chainID: The chain ID for EIP-155 replay protection (137 for Polygon mainnet)
//
// Returns:
//   - *types.Transaction: The signed transaction ready for broadcast
//   - error: If signing fails
func (s *Signer) Sign(tx *types.Transaction, chainID *big.Int) (*types.Transaction, error) {
	if tx == nil {
		return nil, ErrNilTransaction
	}
	if chainID == nil {
		return nil, ErrNilChainID
	}

	// Create EIP-155 signer for replay protection
	signer := types.NewEIP155Signer(chainID)

	// Sign the transaction
	signedTx, err := types.SignTx(tx, signer, s.privateKey)
	if err != nil {
		// SECURITY: Generic error message to avoid leaking internal state
		return nil, errors.New("failed to sign transaction")
	}

	return signedTx, nil
}

// SignDynamicFeeTx signs an EIP-1559 dynamic fee transaction.
// Use this for Polygon transactions to take advantage of dynamic fee pricing.
//
// Parameters:
//   - tx: The unsigned EIP-1559 transaction to sign
//   - chainID: The chain ID for signing (137 for Polygon mainnet)
//
// Returns:
//   - *types.Transaction: The signed transaction ready for broadcast
//   - error: If signing fails
func (s *Signer) SignDynamicFeeTx(tx *types.Transaction, chainID *big.Int) (*types.Transaction, error) {
	if tx == nil {
		return nil, ErrNilTransaction
	}
	if chainID == nil {
		return nil, ErrNilChainID
	}

	// Create London signer for EIP-1559 transactions
	signer := types.NewLondonSigner(chainID)

	// Sign the transaction
	signedTx, err := types.SignTx(tx, signer, s.privateKey)
	if err != nil {
		// SECURITY: Generic error message to avoid leaking internal state
		return nil, errors.New("failed to sign transaction")
	}

	return signedTx, nil
}

// Address returns the public Ethereum address associated with this signer.
// This can be used to verify the signing address or check balances.
//
// Returns:
//   - common.Address: The public address derived from the private key
func (s *Signer) Address() common.Address {
	return s.address
}

// AddressHex returns the public Ethereum address as a hex string.
// This is a convenience method for logging and display purposes.
//
// Returns:
//   - string: The checksummed hex address (e.g., "0x1234...")
func (s *Signer) AddressHex() string {
	return s.address.Hex()
}
