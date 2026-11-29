import 'package:material_ui/material_ui.dart';

import '../main.dart' show brand;

/// Premier lancement : aucun site enregistré.
class WelcomeScreen extends StatelessWidget {
  final VoidCallback onAdd;
  final VoidCallback onDemo;
  const WelcomeScreen({super.key, required this.onAdd, required this.onDemo});

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    return Scaffold(
      body: SafeArea(
        child: Center(
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 440),
            child: Padding(
              padding: const EdgeInsets.all(32),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Align(
                    alignment: Alignment.centerLeft,
                    child: Container(
                      width: 72,
                      height: 72,
                      alignment: Alignment.center,
                      decoration: BoxDecoration(color: brand, borderRadius: BorderRadius.circular(20)),
                      child: const Icon(Icons.visibility_outlined, color: Colors.white, size: 38),
                    ),
                  ),
                  const SizedBox(height: 28),
                  Text('Vigix', style: t.displaySmall?.copyWith(fontWeight: FontWeight.w700)),
                  const SizedBox(height: 8),
                  Text(
                    'Ton infrastructure d\'un coup d\'œil : serveurs, VM, conteneurs, disques et appareils du réseau.',
                    style: t.bodyLarge,
                  ),
                  const SizedBox(height: 36),
                  FilledButton.icon(
                    onPressed: onAdd,
                    icon: const Icon(Icons.qr_code_scanner),
                    label: const Text('Connecter mon Vigix'),
                    style: FilledButton.styleFrom(minimumSize: const Size.fromHeight(52)),
                  ),
                  const SizedBox(height: 12),
                  OutlinedButton(
                    onPressed: onDemo,
                    style: OutlinedButton.styleFrom(minimumSize: const Size.fromHeight(52)),
                    child: const Text('Essayer avec des données de démonstration'),
                  ),
                  const SizedBox(height: 24),
                  Text(
                    'Sur ton hub, lance « vigix pair » : un QR code s\'affiche, il suffit de le scanner.',
                    style: t.bodySmall,
                    textAlign: TextAlign.center,
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
